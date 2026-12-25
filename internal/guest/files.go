package guest

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/scuq/jad/internal/proto"
)

// maxEntries bounds one directory listing.
const maxEntries = 5000

var errNoWork = errors.New("the guest has no work directory")

// relPath checks a path from the daemon: relative, with no "..". os.Root
// also refuses a symlink that leads out of the work directory.
func relPath(p string) (string, error) {
	if p == "" {
		return ".", nil
	}
	if path.IsAbs(p) || strings.ContainsRune(p, 0) || strings.Contains(p, `\`) {
		return "", fmt.Errorf("path %q is not relative to the work directory", p)
	}
	c := path.Clean(p)
	if c == ".." || strings.HasPrefix(c, "../") {
		return "", fmt.Errorf("path %q leads out of the work directory", p)
	}
	return c, nil
}

func inGit(p string) bool { return p == ".git" || strings.HasPrefix(p, ".git/") }

func hashOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func (s *Server) workRoot() (*os.Root, error) {
	if s.root == nil {
		return nil, errNoWork
	}
	return s.root, nil
}

func (s *Server) fsList(p string) (proto.FsList, error) {
	root, err := s.workRoot()
	if err != nil {
		return proto.FsList{}, err
	}
	rel, err := relPath(p)
	if err != nil {
		return proto.FsList{}, err
	}
	f, err := root.Open(rel)
	if err != nil {
		return proto.FsList{}, err
	}
	defer f.Close()
	des, err := f.ReadDir(maxEntries + 1)
	if err != nil && len(des) == 0 {
		return proto.FsList{}, err
	}
	out := proto.FsList{Path: rel, Entries: []proto.FsEntry{}}
	if len(des) > maxEntries {
		des, out.Truncated = des[:maxEntries], true
	}
	for _, de := range des {
		e := proto.FsEntry{Name: de.Name(), Dir: de.IsDir()}
		if de.Type()&fs.ModeSymlink != 0 {
			e.Symlink = true
			// A link that leads out of the work directory counts as a
			// file, so the tree does not open it.
			if st, err := root.Stat(path.Join(rel, de.Name())); err == nil {
				e.Dir, e.Size, e.Mtime = st.IsDir(), st.Size(), st.ModTime().UnixMilli()
			}
		} else if info, err := de.Info(); err == nil {
			e.Mtime = info.ModTime().UnixMilli()
			if !e.Dir {
				e.Size = info.Size()
			}
		}
		out.Entries = append(out.Entries, e)
	}
	slices.SortFunc(out.Entries, func(a, b proto.FsEntry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}

func (s *Server) fsRead(p string) (proto.FsFile, error) {
	rel, data, err := s.readFile(p)
	if err != nil {
		return proto.FsFile{}, err
	}
	if !utf8.Valid(data) {
		return proto.FsFile{}, fmt.Errorf("%s is not UTF-8 text", rel)
	}
	return proto.FsFile{Path: rel, Content: string(data), Hash: hashOf(data), Size: int64(len(data))}, nil
}

// fsWrite writes a temporary file next to the target, syncs it, and renames
// it, so that an agent never reads half a file. It keeps the mode of the
// old file. A file that changed since the read of the editor is a conflict.
func (s *Server) fsWrite(w proto.FsWrite) (proto.FsWritten, error) {
	root, err := s.workRoot()
	if err != nil {
		return proto.FsWritten{}, err
	}
	rel, err := relPath(w.Path)
	if err != nil {
		return proto.FsWritten{}, err
	}
	if rel == "." || inGit(rel) {
		return proto.FsWritten{}, fmt.Errorf("the editor does not write %s", rel)
	}
	if len(w.Content) > proto.MaxFile {
		return proto.FsWritten{}, fmt.Errorf("the text has %d bytes; the editor writes files up to %d KiB", len(w.Content), proto.MaxFile>>10)
	}
	mode := fs.FileMode(0o644)
	switch st, err := root.Lstat(rel); {
	case err == nil:
		if !st.Mode().IsRegular() {
			return proto.FsWritten{}, fmt.Errorf("%s is not a regular file", rel)
		}
		mode = st.Mode().Perm()
		old, err := root.ReadFile(rel)
		if err != nil {
			return proto.FsWritten{}, err
		}
		if cur := hashOf(old); cur != w.BaseHash {
			return proto.FsWritten{Conflict: true, Current: cur}, nil
		}
	case errors.Is(err, fs.ErrNotExist):
		if w.BaseHash != "" {
			return proto.FsWritten{Conflict: true}, nil
		}
	default:
		return proto.FsWritten{}, err
	}

	b := make([]byte, 6)
	_, _ = rand.Read(b)
	tmp := path.Join(path.Dir(rel), "."+path.Base(rel)+".jad-"+hex.EncodeToString(b))
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return proto.FsWritten{}, err
	}
	data := []byte(w.Content)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		// The umask can take bits away at the create.
		err = root.Chmod(tmp, mode)
	}
	if err == nil {
		err = root.Rename(tmp, rel)
	}
	if err != nil {
		_ = root.Remove(tmp)
		return proto.FsWritten{}, err
	}
	return proto.FsWritten{Hash: hashOf(data)}, nil
}

// readFile reads a regular file of at most proto.MaxFile bytes below the
// work directory.
func (s *Server) readFile(p string) (string, []byte, error) {
	root, err := s.workRoot()
	if err != nil {
		return "", nil, err
	}
	rel, err := relPath(p)
	if err != nil {
		return "", nil, err
	}
	st, err := root.Stat(rel)
	if err != nil {
		return "", nil, err
	}
	if !st.Mode().IsRegular() {
		return "", nil, fmt.Errorf("%s is not a regular file", rel)
	}
	if st.Size() > proto.MaxFile {
		return "", nil, fmt.Errorf("%s has %d bytes; jad reads files up to %d KiB", rel, st.Size(), proto.MaxFile>>10)
	}
	data, err := root.ReadFile(rel)
	if err != nil {
		return "", nil, err
	}
	if len(data) > proto.MaxFile {
		return "", nil, fmt.Errorf("%s grew to %d bytes during the read", rel, len(data))
	}
	return rel, data, nil
}
