package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Limits of the folder index. A home directory with source trees, without
// the skipped directories, has some thousand directories at depth 6. The
// time limit keeps the dialog usable on a slow or network file system.
const (
	maxIndex    = 20000
	maxDepth    = 6
	indexBudget = 2 * time.Second
	indexTTL    = 30 * time.Second
)

// skipDirs hold build output or packages, many directories that nobody
// adds as a repo or a folder grant.
var skipDirs = map[string]bool{
	"node_modules": true, "__pycache__": true, "site-packages": true, "venv": true,
}

// IndexEntry is one directory of the folder index.
type IndexEntry struct {
	Rel  string `json:"p"`           // relative to the home directory, with "/"
	Git  bool   `json:"g,omitempty"` // it has .git
	Repo string `json:"r,omitempty"` // the ID if it is registered
}

// DirIndex is the answer of GET /v1/fs/index.
type DirIndex struct {
	Home      string       `json:"home"`
	Dirs      []IndexEntry `json:"dirs"`
	Truncated bool         `json:"truncated"`
}

type fsIndexCache struct {
	mu sync.Mutex
	at map[bool]time.Time
	v  map[bool]DirIndex
}

// DirIndex returns the directories below the home directory, the nearest
// first, for the search of the folder dialog. It gives no file names. It
// follows no symlink, so each path is below the home directory. Hidden
// directories are in it only with hidden set. A result is reused for 30
// seconds, so each key press of the dialog costs no walk.
func (d *Daemon) DirIndex(hidden bool) (DirIndex, error) {
	home, err := filepath.EvalSymlinks(d.opt.Paths.Home)
	if err != nil {
		return DirIndex{}, err
	}
	c := &d.fsIndex
	c.mu.Lock()
	idx, ok := c.v[hidden]
	if !ok || idx.Home != home || time.Since(c.at[hidden]) > indexTTL {
		idx = walkIndex(home, hidden)
		if c.v == nil {
			c.v, c.at = map[bool]DirIndex{}, map[bool]time.Time{}
		}
		c.v[hidden], c.at[hidden] = idx, time.Now()
	}
	c.mu.Unlock()
	repos := map[string]string{}
	for _, r := range d.reg.List() {
		repos[r.Path] = r.ID
	}
	out := DirIndex{Home: home, Truncated: idx.Truncated, Dirs: make([]IndexEntry, len(idx.Dirs))}
	for i, e := range idx.Dirs {
		e.Repo = repos[filepath.Join(home, filepath.FromSlash(e.Rel))]
		out.Dirs[i] = e
	}
	return out, nil
}

// walkIndex reads the tree breadth first, so a limit drops the deepest
// directories.
func walkIndex(home string, hidden bool) DirIndex {
	type item struct {
		rel   string
		depth int
	}
	out := DirIndex{Home: home, Dirs: []IndexEntry{}}
	deadline := time.Now().Add(indexBudget)
	queue := []item{{"", 0}}
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		if time.Now().After(deadline) {
			out.Truncated = true
			break
		}
		abs := filepath.Join(home, filepath.FromSlash(it.rel))
		entries, err := os.ReadDir(abs)
		if err != nil {
			continue
		}
		cargo := false
		for _, e := range entries {
			if e.Name() == "Cargo.toml" && e.Type().IsRegular() {
				cargo = true
			}
		}
		for _, e := range entries {
			name := e.Name()
			if !e.IsDir() || skipDirs[name] || name == ".git" ||
				(!hidden && strings.HasPrefix(name, ".")) ||
				(cargo && name == "target") {
				continue
			}
			rel := name
			if it.rel != "" {
				rel = it.rel + "/" + name
			}
			if rel == "go/pkg" {
				continue
			}
			if len(out.Dirs) == maxIndex {
				out.Truncated = true
				return out
			}
			out.Dirs = append(out.Dirs, IndexEntry{Rel: rel, Git: isGit(filepath.Join(abs, name))})
			if it.depth+1 < maxDepth {
				queue = append(queue, item{rel, it.depth + 1})
			}
		}
	}
	return out
}
