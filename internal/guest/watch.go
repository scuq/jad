package guest

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/scuq/jad/internal/proto"
)

const (
	// watchDelay collects the events of one save or one build step into
	// one message.
	watchDelay = 100 * time.Millisecond
	// maxChange bounds the paths of one message. Above it, the message
	// says that all files can have changed.
	maxChange = 1000
	// maxWatch bounds the watched directories. inotify has a limit for
	// each user, which the processes of the agent also need.
	maxWatch = 20000
)

// skipDir reports whether the watch leaves out a directory: .git changes
// with each git command, and node_modules can have 100000 directories.
func skipDir(name string) bool { return name == ".git" || name == "node_modules" }

// watchTree watches dir and its subdirectories and calls emit with the
// changed paths, relative to dir, until stop closes.
func watchTree(dir string, emit func(proto.FsChange), stop <-chan struct{}) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()
	count, budget := 0, watchBudget()
	full := false
	add := func(root string) {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if p != dir && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			cost := watchCost(p)
			if count+cost > budget {
				full = true
				return filepath.SkipAll
			}
			if w.Add(p) == nil {
				count += cost
			}
			return nil
		})
	}
	add(dir)

	pending := map[string]struct{}{}
	all := false
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	for {
		select {
		case <-stop:
			return nil
		case ev, ok := <-w.Events:
			if !ok {
				return nil
			}
			rel, err := filepath.Rel(dir, ev.Name)
			if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
				continue
			}
			rel = filepath.ToSlash(rel)
			if ev.Has(fsnotify.Create) && !full {
				// Lstat: a link to a directory is not watched, because it
				// can lead out of the work directory.
				if st, err := os.Lstat(ev.Name); err == nil && st.IsDir() {
					add(ev.Name)
				}
			}
			if len(pending) < maxChange {
				pending[rel] = struct{}{}
			} else {
				all = true
			}
			timer.Reset(watchDelay)
		case <-w.Errors:
			// An overflow of the kernel queue loses events.
			all = true
			timer.Reset(watchDelay)
		case <-timer.C:
			c := proto.FsChange{All: all}
			if !all {
				for p := range pending {
					c.Paths = append(c.Paths, p)
				}
				slices.Sort(c.Paths)
			}
			clear(pending)
			all = false
			emit(c)
		}
	}
}
