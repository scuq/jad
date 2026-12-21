// Package folder keeps the grants of host folders to repo containers. A
// grant names a directory below the home directory, read-only or writable,
// and ends like an egress rule. The daemon mounts each grant in force at
// /folders/NAME in the container of its repo.
package folder

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/scuq/jad/internal/fsutil"
	"github.com/scuq/jad/internal/lifetime"
)

// Dir is the directory of the folders in a container.
const Dir = "/folders"

const fileVersion = 1

var (
	// ErrBadInput reports a bad lifetime or name.
	ErrBadInput = errors.New("bad input")
	// ErrRefused reports a folder that a grant cannot name.
	ErrRefused = errors.New("folder refused")
	// ErrNoGrant reports a grant that does not exist.
	ErrNoGrant = errors.New("no such folder grant")
)

// Grant gives a repo one host folder.
type Grant struct {
	ID    string `json:"id"`
	Repo  string `json:"repo"`
	Path  string `json:"path"` // on the host, with no symlink
	Name  string `json:"name"` // the directory below /folders
	Write bool   `json:"write,omitempty"`
	// Shared is the directory of the registered repo that the grant shows,
	// or empty. Such a grant is read-only and has an end (ADR-022).
	Shared    string    `json:"shared,omitempty"`
	Until     time.Time `json:"until,omitzero"` // zero for no time limit
	UntilStop bool      `json:"until_stop,omitempty"`
	Created   time.Time `json:"created"`
}

// Active reports whether the grant is in force at now.
func (g Grant) Active(now time.Time) bool { return g.Until.IsZero() || now.Before(g.Until) }

// Options configure a Manager.
type Options struct {
	Path string // the grants file
	Home string // a folder must be below it
	// Deny are directories that a folder must not be, be in, or hold, as
	// the key store and the state of jad, and the storage of podman.
	Deny  []string
	Audit func(actor, action, repo string, detail map[string]any, err error)
	// OnEnd is called, without a lock, for each repo with a grant that
	// ended or got a new end, so the daemon changes the mounts.
	OnEnd func(repo string)
}

type grantsFile struct {
	Version int     `json:"version"`
	Grants  []Grant `json:"grants"`
}

// Manager holds the folder grants of all repos.
type Manager struct {
	opt   Options
	mu    sync.Mutex
	gs    map[string]Grant // by ID
	timer *time.Timer
}

// DefaultDeny returns the directories below home that no folder grant
// reaches: keys, credentials, and the configuration of tools that run code.
func DefaultDeny(home string) []string {
	var out []string
	for _, p := range []string{
		".ssh", ".gnupg", ".password-store", ".aws", ".kube", ".docker",
		// Settings, hooks, and skills of the agents on the host (ADR-009).
		".claude", ".codex", ".agents",
		".config/containers", ".config/systemd", ".config/autostart",
		".local/share/containers", ".local/share/keyrings",
	} {
		out = append(out, filepath.Join(home, p))
	}
	return out
}

// New reads the grants and drops those that ended.
func New(opt Options) (*Manager, error) {
	if opt.Audit == nil {
		opt.Audit = func(string, string, string, map[string]any, error) {}
	}
	m := &Manager{opt: opt, gs: map[string]Grant{}}
	var f grantsFile
	data, err := os.ReadFile(opt.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(data, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", opt.Path, err)
		}
	}
	now := time.Now()
	for _, g := range f.Grants {
		if g.Active(now) {
			m.gs[g.ID] = g
		}
	}
	m.mu.Lock()
	err = m.saveLocked()
	m.scheduleLocked()
	m.mu.Unlock()
	return m, err
}

// Close stops the timer.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.timer != nil {
		m.timer.Stop()
	}
}

// Check resolves path and returns it if a grant can name it. The folder
// must be a directory strictly below the home directory, must not be, be
// in, or hold a denied directory, and must not be, be in, or hold a repo.
func (m *Manager) Check(path string, repos []string) (string, error) {
	real, _, err := m.check(path, "", repos, false)
	return real, err
}

// CheckShare is Check for a grant to the repo with the directory own, with
// one more permission: path can be the directory of another registered
// repo, or a directory in it. CheckShare then returns the directory of
// that repo as shared, and the grant must go through GrantShared.
func (m *Manager) CheckShare(path, own string, repos []string) (real, shared string, err error) {
	return m.check(path, own, repos, true)
}

func (m *Manager) check(path, own string, repos []string, share bool) (string, string, error) {
	if path == "" || strings.ContainsAny(path, "\x00\n") || !filepath.IsAbs(path) {
		return "", "", fmt.Errorf("%w: %q is not an absolute path", ErrRefused, path)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", "", fmt.Errorf("%w: %w", ErrRefused, err)
	}
	st, err := os.Stat(real)
	if err != nil || !st.IsDir() {
		return "", "", fmt.Errorf("%w: %s is not a directory", ErrRefused, path)
	}
	home := resolve(m.opt.Home)
	if !below(real, home) {
		return "", "", fmt.Errorf("%w: %s is not below %s", ErrRefused, real, home)
	}
	for _, d := range m.opt.Deny {
		d = resolve(d)
		if real == d || below(real, d) || below(d, real) {
			return "", "", fmt.Errorf("%w: %s is, is in, or holds %s", ErrRefused, real, d)
		}
	}
	shared := ""
	if own != "" {
		own = resolve(own)
	}
	for _, r := range repos {
		r = resolve(r)
		switch {
		case below(r, real):
			return "", "", fmt.Errorf("%w: %s holds the repo %s", ErrRefused, real, r)
		case real != r && !below(real, r):
		case !share:
			return "", "", fmt.Errorf("%w: %s is or is in the repo %s", ErrRefused, real, r)
		case r == own:
			return "", "", fmt.Errorf("%w: %s is in the repo of this container, which is at /workspace", ErrRefused, real)
		default:
			shared = r
		}
	}
	return real, shared, nil
}

// resolve returns p with its symlinks resolved, or p as it is if it does
// not exist.
func resolve(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// below reports whether p is strictly below dir.
func below(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, "../") && !filepath.IsAbs(rel)
}

// Name returns a directory name for the base name of path: only A-Z, a-z,
// 0-9, dot, dash, and underscore, at most 64 characters, with no dot first.
func Name(path string) string {
	var b strings.Builder
	for _, r := range filepath.Base(path) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	s := strings.TrimLeft(b.String(), ".")
	if len(s) > 64 {
		s = s[:64]
	}
	return cmp.Or(s, "folder")
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func detail(g Grant) map[string]any {
	d := map[string]any{"grant": g.ID, "path": g.Path, "name": g.Name, "write": g.Write}
	if !g.Until.IsZero() {
		d["until"] = g.Until.UTC().Format(time.RFC3339)
	}
	if g.UntilStop {
		d["until_stop"] = true
	}
	if g.Shared != "" {
		d["shared_repo"] = g.Shared
	}
	return d
}

func (m *Manager) saveLocked() error {
	f := grantsFile{Version: fileVersion, Grants: make([]Grant, 0, len(m.gs))}
	for _, g := range m.gs {
		f.Grants = append(f.Grants, g)
	}
	slices.SortFunc(f.Grants, func(a, b Grant) int { return cmp.Compare(a.ID, b.ID) })
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(m.opt.Path, append(data, '\n'), 0o600)
}

// Grants returns the grants in force of a repo, or of all repos if repo is
// empty, by repo and name.
func (m *Manager) Grants(repo string) []Grant {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	out := []Grant{}
	for _, g := range m.gs {
		if (repo == "" || g.Repo == repo) && g.Active(now) {
			out = append(out, g)
		}
	}
	slices.SortFunc(out, func(a, b Grant) int {
		return cmp.Or(cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.Name, b.Name))
	})
	return out
}

// Grant gives repo the folder path, which Check returned, for a lifetime.
// A second grant of the same folder replaces the end and the access of the
// first.
func (m *Manager) Grant(repo, path string, write bool, life string) (Grant, error) {
	return m.grant(repo, path, "", write, life)
}

// GrantShared gives repo a directory of another registered repo, whose
// directory is shared. The grant is read-only and must have an end: the
// lifetime "permanent" is refused.
func (m *Manager) GrantShared(repo, path, shared, life string) (Grant, error) {
	if life == "permanent" {
		return Grant{}, fmt.Errorf("%w: a grant of another repo needs an end: 5m, 15m, 1h, or stop", ErrRefused)
	}
	return m.grant(repo, path, shared, false, life)
}

func (m *Manager) grant(repo, path, shared string, write bool, life string) (Grant, error) {
	now := time.Now().UTC()
	until, untilStop, err := lifetime.Parse(life, now)
	if err != nil {
		return Grant{}, fmt.Errorf("%w: %w", ErrBadInput, err)
	}
	m.mu.Lock()
	g := Grant{ID: newID(), Repo: repo, Path: path, Created: now}
	names := map[string]bool{}
	for id, old := range m.gs {
		if old.Repo != repo {
			continue
		}
		if old.Path == path {
			g.ID, g.Created, g.Name = old.ID, old.Created, old.Name
			delete(m.gs, id)
			continue
		}
		names[old.Name] = true
	}
	if g.Name == "" {
		base := Name(path)
		g.Name = base
		for i := 2; names[g.Name]; i++ {
			g.Name = base + "-" + strconv.Itoa(i)
		}
	}
	g.Write, g.Until, g.UntilStop, g.Shared = write, until, untilStop, shared
	m.gs[g.ID] = g
	err = m.saveLocked()
	m.scheduleLocked()
	m.mu.Unlock()
	m.opt.Audit("user", "folder.grant", repo, detail(g), err)
	return g, err
}

// Extend gives a grant of repo a new end, counted from now.
func (m *Manager) Extend(repo, id, life string) (Grant, error) {
	m.mu.Lock()
	g, ok := m.gs[id]
	m.mu.Unlock()
	if !ok || g.Repo != repo {
		return Grant{}, ErrNoGrant
	}
	if g.Shared != "" {
		return m.GrantShared(repo, g.Path, g.Shared, life)
	}
	return m.Grant(repo, g.Path, g.Write, life)
}

// Revoke ends a grant of repo now.
func (m *Manager) Revoke(repo, id string) error {
	found := false
	m.removeWhere("user", "folder.revoke", func(g Grant) bool {
		found = found || (g.ID == id && g.Repo == repo)
		return g.ID == id && g.Repo == repo
	})
	if !found {
		return ErrNoGrant
	}
	return nil
}

// EndRepo removes the grants of the repo that end when its container stops.
func (m *Manager) EndRepo(repo string) {
	m.removeWhere("daemon", "folder.expire", func(g Grant) bool { return g.Repo == repo && g.UntilStop })
}

// KeepStopGrants removes the grants that end when a container stops, except
// those of the repos in running.
func (m *Manager) KeepStopGrants(running map[string]bool) {
	m.removeWhere("daemon", "folder.expire", func(g Grant) bool { return g.UntilStop && !running[g.Repo] })
}

// RemoveRepo removes all grants of a repo.
func (m *Manager) RemoveRepo(repo string) {
	m.removeWhere("daemon", "folder.revoke", func(g Grant) bool { return g.Repo == repo })
}

func (m *Manager) removeWhere(actor, action string, drop func(Grant) bool) {
	m.mu.Lock()
	var gone []Grant
	for id, g := range m.gs {
		if drop(g) {
			gone = append(gone, g)
			delete(m.gs, id)
		}
	}
	if len(gone) == 0 {
		m.mu.Unlock()
		return
	}
	err := m.saveLocked()
	m.scheduleLocked()
	m.mu.Unlock()
	repos := map[string]bool{}
	for _, g := range gone {
		m.opt.Audit(actor, action, g.Repo, detail(g), err)
		repos[g.Repo] = true
	}
	if m.opt.OnEnd != nil {
		for r := range repos {
			m.opt.OnEnd(r)
		}
	}
}

// scheduleLocked sets the timer to the next end of a grant.
func (m *Manager) scheduleLocked() {
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
	var next time.Time
	for _, g := range m.gs {
		if !g.Until.IsZero() && (next.IsZero() || g.Until.Before(next)) {
			next = g.Until
		}
	}
	if !next.IsZero() {
		m.timer = time.AfterFunc(max(time.Until(next), 0), m.expire)
	}
}

func (m *Manager) expire() {
	now := time.Now()
	m.removeWhere("daemon", "folder.expire", func(g Grant) bool { return !g.Active(now) })
	m.mu.Lock()
	m.scheduleLocked()
	m.mu.Unlock()
}
