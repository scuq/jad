package guest

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/scuq/jad/internal/proto"
)

// maxHomeFile bounds a file of home.read. A login file has some KiB.
const maxHomeFile = 256 << 10

// homePath returns the path of rel below the home directory. The guest
// runs as the agent, so a symlink that the agent made leads only to a
// file that the agent can change itself.
func (s *Server) homePath(rel string) (string, error) {
	if s.cfg.HostMode {
		return "", errors.New("a guest on the host does not read or write the home of the user")
	}
	if s.cfg.Home == "" {
		return "", errors.New("home: the guest has no home directory")
	}
	if !filepath.IsLocal(rel) {
		return "", fmt.Errorf("home: %q is not below the home directory", rel)
	}
	return filepath.Join(s.cfg.Home, rel), nil
}

func (s *Server) readHome(p proto.HomeRead) (proto.HomeData, error) {
	path, err := s.homePath(p.Path)
	if err != nil {
		return proto.HomeData{}, err
	}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return proto.HomeData{Missing: true}, nil
	}
	if err != nil {
		return proto.HomeData{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxHomeFile+1))
	if err != nil {
		return proto.HomeData{}, err
	}
	if len(b) > maxHomeFile {
		return proto.HomeData{}, fmt.Errorf("home: %s is larger than %d bytes", p.Path, maxHomeFile)
	}
	return proto.HomeData{Data: b}, nil
}

// writeHome replaces the file in one step, so an agent that reads it at
// the same time gets the old or the new content.
func (s *Server) writeHome(p proto.HomeWrite) error {
	path, err := s.homePath(p.Path)
	if err != nil {
		return err
	}
	if p.IfMissing {
		if _, err := os.Lstat(path); err == nil {
			return nil
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".jad-*")
	if err != nil {
		return err
	}
	_, err = f.Write(p.Data)
	if err == nil {
		err = f.Chmod(0o600)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}
