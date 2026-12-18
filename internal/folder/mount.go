package folder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// MountInfo is one mount below the folder directory of a repo, in the mount
// namespace of rootless podman.
type MountInfo struct {
	ReadOnly bool
	Shared   bool
}

// Mounter changes mounts in the mount namespace of rootless podman. The
// host does not see these mounts.
type Mounter interface {
	// Mounts returns the mounts at dir and below it, by mount point.
	Mounts(ctx context.Context, dir string) (map[string]MountInfo, error)
	// Share makes dir a mount point of its own with shared propagation, so
	// a container that mounts it with rslave sees each later mount below
	// it.
	Share(ctx context.Context, dir string) error
	// Bind mounts src at dst. A read-only mount is read-only before it
	// shows anywhere: a remount does not reach the copies in containers.
	Bind(ctx context.Context, src, dst string, readOnly bool) error
	// Unmount detaches dst lazily, so a process in the folder does not
	// block it.
	Unmount(ctx context.Context, dst string) error
}

// Unshare is the Mounter that runs mount, umount, and findmnt through
// podman unshare, with no shell.
type Unshare struct{}

func unshare(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "podman", append([]string{"unshare"}, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("podman unshare %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// Mounts implements Mounter.
func (Unshare) Mounts(ctx context.Context, dir string) (map[string]MountInfo, error) {
	out, err := unshare(ctx, "findmnt", "--json", "--list", "--output", "TARGET,OPTIONS,PROPAGATION")
	if err != nil {
		return nil, err
	}
	var f struct {
		Filesystems []struct {
			Target      string `json:"target"`
			Options     string `json:"options"`
			Propagation string `json:"propagation"`
		} `json:"filesystems"`
	}
	if err := json.Unmarshal(out, &f); err != nil {
		return nil, fmt.Errorf("findmnt: %w", err)
	}
	m := map[string]MountInfo{}
	for _, fs := range f.Filesystems {
		if fs.Target == dir || below(fs.Target, dir) {
			m[fs.Target] = MountInfo{
				ReadOnly: slices.Contains(strings.Split(fs.Options, ","), "ro"),
				Shared:   slices.Contains(strings.Split(fs.Propagation, ","), "shared"),
			}
		}
	}
	return m, nil
}

// Share implements Mounter.
func (Unshare) Share(ctx context.Context, dir string) error {
	if _, err := unshare(ctx, "mount", "--bind", dir, dir); err != nil {
		return err
	}
	_, err := unshare(ctx, "mount", "--make-shared", dir)
	return err
}

// Bind implements Mounter. util-linux 2.39 and later set the read-only flag
// through the new mount API before the mount attaches. Sync checks the
// result, for an older util-linux.
func (Unshare) Bind(ctx context.Context, src, dst string, readOnly bool) error {
	args := []string{"mount", "--bind"}
	if readOnly {
		args = append(args, "-o", "ro")
	}
	_, err := unshare(ctx, append(args, "--", src, dst)...)
	return err
}

// Unmount implements Mounter.
func (Unshare) Unmount(ctx context.Context, dst string) error {
	_, err := unshare(ctx, "umount", "--lazy", "--", dst)
	return err
}

// Fake is a Mounter in memory, for tests.
type Fake struct {
	mu sync.Mutex
	M  map[string]MountInfo
	// Src holds the source of each bind mount.
	Src map[string]string
	// IgnoreReadOnly makes Bind ignore readOnly, as an old util-linux.
	IgnoreReadOnly bool
}

// NewFake returns an empty Fake.
func NewFake() *Fake { return &Fake{M: map[string]MountInfo{}, Src: map[string]string{}} }

// Mounts implements Mounter.
func (f *Fake) Mounts(_ context.Context, dir string) (map[string]MountInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]MountInfo{}
	for k, v := range f.M {
		if k == dir || below(k, dir) {
			out[k] = v
		}
	}
	return out, nil
}

// Share implements Mounter.
func (f *Fake) Share(_ context.Context, dir string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.M[dir] = MountInfo{Shared: true}
	return nil
}

// Bind implements Mounter.
func (f *Fake) Bind(_ context.Context, src, dst string, readOnly bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := os.Stat(dst); err != nil {
		return err
	}
	f.M[dst] = MountInfo{ReadOnly: readOnly && !f.IgnoreReadOnly}
	f.Src[dst] = src
	return nil
}

// Unmount implements Mounter.
func (f *Fake) Unmount(_ context.Context, dst string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.M[dst]; !ok {
		return errors.New("not mounted")
	}
	delete(f.M, dst)
	delete(f.Src, dst)
	return nil
}

// ErrNotReadOnly reports a read-only grant whose mount came out writable.
var ErrNotReadOnly = errors.New("the mount is not read-only (util-linux 2.39 or later is necessary)")

// Sync makes the mounts below dir equal to the grants: dir is a shared
// mount point, each grant is mounted at dir/NAME with its access, and no
// other mount is below dir. It returns the grants that it could not mount.
func Sync(ctx context.Context, mt Mounter, dir string, grants []Grant) (map[string]error, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	have, err := mt.Mounts(ctx, dir)
	if err != nil {
		return nil, err
	}
	if !have[dir].Shared {
		if err := mt.Share(ctx, dir); err != nil {
			return nil, err
		}
	}
	want := map[string]Grant{}
	for _, g := range grants {
		want[filepath.Join(dir, g.Name)] = g
	}
	// Remove the mounts that no grant names, deepest first.
	points := make([]string, 0, len(have))
	for p := range have {
		if p != dir {
			points = append(points, p)
		}
	}
	slices.SortFunc(points, func(a, b string) int { return len(b) - len(a) })
	var errs []error
	for _, p := range points {
		g, ok := want[p]
		if ok && have[p].ReadOnly == !g.Write {
			continue
		}
		if err := mt.Unmount(ctx, p); err != nil {
			errs = append(errs, err)
			continue
		}
		delete(have, p)
	}
	failed := map[string]error{}
	for p, g := range want {
		if _, ok := have[p]; ok {
			continue
		}
		if err := os.MkdirAll(p, 0o700); err != nil {
			failed[g.ID] = err
			continue
		}
		if err := mt.Bind(ctx, g.Path, p, !g.Write); err != nil {
			failed[g.ID] = err
			continue
		}
		if !g.Write {
			now, err := mt.Mounts(ctx, p)
			if err != nil || !now[p].ReadOnly {
				_ = mt.Unmount(ctx, p)
				failed[g.ID] = ErrNotReadOnly
			}
		}
	}
	// Remove the empty mount points of ended grants. Remove fails on a
	// directory with content, which is right: it is not a mount point.
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if p := filepath.Join(dir, e.Name()); e.IsDir() {
				if _, ok := want[p]; !ok {
					_ = os.Remove(p)
				}
			}
		}
	}
	return failed, errors.Join(errs...)
}
