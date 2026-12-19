// Package janitor finds the caches and leftovers of jad and removes them on
// a request of the user (ADR-017). It reports the processes of jad too. It
// removes nothing by itself.
package janitor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/scuq/jad/internal/podman"
)

// The kinds of items.
const (
	KindImageDangling   = "image.dangling"
	KindImageLegacy     = "image.legacy"
	KindContainerOrphan = "container.orphan"
	KindVolumeOrphan    = "volume.orphan"
	KindVolumeLegacy    = "volume.legacy"
	KindStateOrphan     = "state.orphan"
	KindGuestOld        = "guest.old"
	KindCache           = "cache"
	KindClaude          = "claude"
	KindBuild           = "build.output"
)

// DefaultDays is the age in days from which Claude data is old.
const DefaultDays = 30

// Item is one thing that the janitor can remove.
type Item struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Repo     string    `json:"repo,omitempty"`
	RepoName string    `json:"repo_name,omitempty"`
	Label    string    `json:"label"`
	Target   string    `json:"target"`
	Bytes    int64     `json:"bytes"`
	Partial  bool      `json:"partial,omitempty"` // the count stopped at the time limit
	Modified time.Time `json:"modified,omitzero"`
	// Safe items go with a clean with safe set. Other items go only by ID.
	Safe bool `json:"safe"`
	// Skip tells why the item cannot go now. Such an item stays.
	Skip string `json:"skip,omitempty"`
	// Note tells what goes with the item.
	Note string `json:"note,omitempty"`

	// With cutoff set, a clean removes only the entries of Target that are
	// older. With nested, it looks at the entries one level down.
	cutoff time.Time
	nested bool
}

// Repo is a repo of the registry, as the janitor sees it.
type Repo struct {
	ID      string
	Name    string
	Path    string
	Host    bool
	Running bool
}

// Deps are the inputs of Scan and Clean.
type Deps struct {
	Store    podman.Store // nil on a host without containers
	Repos    []Repo
	StateDir string // the parent of the state directories of the repos
	GuestDir string // the directory of the guest binaries
	// GuestInUse are the guest binaries that run now, by path. The guest
	// of this daemon is always in it.
	GuestInUse map[string]bool
	Home       string // the home directory of the user, for host repos
	Days       int    // DefaultDays if zero
	Now        time.Time
	// HomeVolume returns the name of the home volume of a repo ID.
	HomeVolume func(id string) string
	// LegacyVolume returns the name of the home volume of aditor.
	LegacyVolume func(id string) string
	// LegacyCopied reports that the copy of the aditor volume of a repo
	// is done.
	LegacyCopied func(id string) bool
}

// Result is the outcome of the removal of one item.
type Result struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Bytes int64  `json:"bytes"`
	Error string `json:"error,omitempty"`
}

// Errors of Clean.
var (
	ErrUnknownItem = errors.New("no such item: run the scan again")
	ErrNothing     = errors.New("give item IDs or safe")
)

func itemID(kind, target string) string {
	sum := sha256.Sum256([]byte(kind + "\x00" + target))
	return hex.EncodeToString(sum[:])[:10]
}

func (d *Deps) days() int {
	if d.Days <= 0 {
		return DefaultDays
	}
	return d.Days
}

// Reclaim returns the bytes of the items that a safe clean removes now.
func Reclaim(items []Item) int64 {
	var n int64
	for _, it := range items {
		if it.Safe && it.Skip == "" {
			n += it.Bytes
		}
	}
	return n
}

// Clean scans again and removes the items with the given IDs, or each
// safe item if safe is set. It never removes an item with a reason to
// skip. It returns one result for each item that it tried.
func Clean(ctx context.Context, d Deps, ids []string, safe bool) ([]Result, error) {
	if len(ids) == 0 && !safe {
		return nil, ErrNothing
	}
	items, err := Scan(ctx, d)
	if err != nil {
		return nil, err
	}
	byID := map[string]Item{}
	for _, it := range items {
		byID[it.ID] = it
	}
	var pick []Item
	for _, id := range ids {
		it, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrUnknownItem, id)
		}
		pick = append(pick, it)
	}
	if safe {
		for _, it := range items {
			if it.Safe && !slices.Contains(ids, it.ID) {
				pick = append(pick, it)
			}
		}
	}
	var out []Result
	for _, it := range pick {
		r := Result{ID: it.ID, Kind: it.Kind, Label: it.Label}
		if it.Skip != "" {
			r.Error = it.Skip
		} else if err := remove(ctx, d, it); err != nil {
			r.Error = err.Error()
		} else {
			r.Bytes = it.Bytes
		}
		out = append(out, r)
	}
	return out, nil
}

func remove(ctx context.Context, d Deps, it Item) error {
	switch it.Kind {
	case KindImageDangling, KindImageLegacy:
		return d.Store.ImageRemove(ctx, it.Target)
	case KindContainerOrphan:
		return d.Store.ContainerRemoveStopped(ctx, it.Target)
	case KindVolumeOrphan, KindVolumeLegacy:
		return d.Store.VolumeRemoveUnused(ctx, it.Target)
	}
	if !it.cutoff.IsZero() {
		return removeOlder(it.Target, it.cutoff, it.nested)
	}
	return removeTree(it.Target)
}

// removeTree removes a tree. It first makes each directory writable, as
// the module cache of Go has read-only directories. It does not follow a
// symbolic link.
func removeTree(path string) error {
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if st.IsDir() {
		_ = filepath.WalkDir(path, func(p string, e os.DirEntry, err error) error {
			if err == nil && e.IsDir() {
				if info, ierr := e.Info(); ierr == nil && info.Mode().Perm()&0o700 != 0o700 {
					_ = os.Chmod(p, info.Mode().Perm()|0o700)
				}
			}
			return nil
		})
	}
	return os.RemoveAll(path)
}

// removeOlder removes each entry of dir whose newest change is before
// cutoff. With nested, it looks at the entries of each directory of dir.
func removeOlder(dir string, cutoff time.Time, nested bool) error {
	var errs []error
	for _, p := range oldEntries(dir, cutoff, nested) {
		errs = append(errs, removeTree(p))
	}
	return errors.Join(errs...)
}

// oldEntries returns the entries of dir whose newest change is before
// cutoff. With nested, it returns such entries of each directory of dir,
// as the sessions in the project directories of Claude.
func oldEntries(dir string, cutoff time.Time, nested bool) []string {
	var out []string
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range es {
		p := filepath.Join(dir, e.Name())
		if e.Type()&os.ModeSymlink != 0 {
			continue
		}
		if nested {
			if e.IsDir() {
				out = append(out, oldEntries(p, cutoff, false)...)
			}
			continue
		}
		if newest(p).Before(cutoff) {
			out = append(out, p)
		}
	}
	return out
}

// newest returns the newest change of a file or of a tree.
func newest(path string) time.Time {
	var t time.Time
	_ = filepath.WalkDir(path, func(_ string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, ierr := e.Info(); ierr == nil && info.ModTime().After(t) {
			t = info.ModTime()
		}
		return nil
	})
	return t
}

// within reports that path is below root.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
}
