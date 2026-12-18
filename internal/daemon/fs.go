package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/scuq/aditor/internal/registry"
)

// maxDirs limits the entries of one listing. A larger directory gives the
// first entries in name order and Truncated.
const maxDirs = 2000

// DirEntry is one directory in a listing.
type DirEntry struct {
	Name   string `json:"name"`
	Path   string `json:"path"` // canonical, below the home directory
	Git    bool   `json:"git"`  // it has .git
	Hidden bool   `json:"hidden"`
	Repo   string `json:"repo,omitempty"` // the ID if it is registered
}

// DirList is the answer of GET /v1/fs.
type DirList struct {
	Path      string     `json:"path"`
	Home      string     `json:"home"`
	Parent    string     `json:"parent,omitempty"` // empty for the home directory
	Git       bool       `json:"git"`
	Repo      string     `json:"repo,omitempty"`
	Dirs      []DirEntry `json:"dirs"`
	Truncated bool       `json:"truncated"`
}

// ListDir returns the subdirectories of a directory below the home
// directory, for the folder dialog. It gives no file names and no content.
// A symlink counts only if it resolves to a directory below the home
// directory. An empty path is the home directory.
func (d *Daemon) ListDir(path string) (DirList, error) {
	home, err := filepath.EvalSymlinks(d.opt.Paths.Home)
	if err != nil {
		return DirList{}, err
	}
	if path == "" {
		path = home
	}
	if !filepath.IsAbs(path) || slices.Contains(strings.Split(filepath.ToSlash(path), "/"), "..") {
		return DirList{}, fmt.Errorf("%w: the path must be absolute, with no ..", registry.ErrBadPath)
	}
	canon, err := filepath.EvalSymlinks(path)
	if err != nil {
		return DirList{}, fmt.Errorf("%w: %v", registry.ErrBadPath, err)
	}
	if !below(home, canon) {
		return DirList{}, fmt.Errorf("%w: %s is not below the home directory", registry.ErrBadPath, canon)
	}
	entries, err := os.ReadDir(canon)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return DirList{}, fmt.Errorf("%w: no permission to read %s", registry.ErrBadPath, canon)
		}
		return DirList{}, fmt.Errorf("%w: %v", registry.ErrBadPath, err)
	}
	repos := map[string]string{}
	for _, r := range d.reg.List() {
		repos[r.Path] = r.ID
	}
	out := DirList{Path: canon, Home: home, Git: isGit(canon), Repo: repos[canon], Dirs: []DirEntry{}}
	if canon != home {
		out.Parent = filepath.Dir(canon)
	}
	for _, e := range entries {
		p := filepath.Join(canon, e.Name())
		switch {
		case e.IsDir():
		case e.Type()&fs.ModeSymlink != 0:
			t, err := filepath.EvalSymlinks(p)
			if err != nil || !below(home, t) {
				continue
			}
			if st, err := os.Stat(t); err != nil || !st.IsDir() {
				continue
			}
			p = t
		default:
			continue
		}
		if len(out.Dirs) == maxDirs {
			out.Truncated = true
			break
		}
		out.Dirs = append(out.Dirs, DirEntry{
			Name: e.Name(), Path: p, Git: isGit(p),
			Hidden: strings.HasPrefix(e.Name(), "."), Repo: repos[p],
		})
	}
	return out, nil
}

// below reports whether p is home or below it. Both are canonical.
func below(home, p string) bool {
	rel, err := filepath.Rel(home, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

func isGit(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}
