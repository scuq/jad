// Package secret keeps named secrets encrypted on the host. A repo gets the
// value of a secret only while a grant for that repo and that secret is in
// force. No ciphertext and no key goes into a container.
package secret

import (
	"cmp"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"sync"
	"time"

	"golang.org/x/crypto/chacha20poly1305"

	"github.com/scuq/jad/internal/fsutil"
	"github.com/scuq/jad/internal/lifetime"
)

const (
	// MaxValue bounds one value. A token or an API key is below 1 KiB.
	MaxValue    = 64 << 10
	maxName     = 64
	fileVersion = 1
)

// Errors of the manager.
var (
	ErrBadInput = errors.New("secret: input is not valid")
	ErrNoSecret = errors.New("no such secret")
	ErrNoGrant  = errors.New("no grant in force for this secret")
)

// Secret describes one secret of the store. It never holds the value.
type Secret struct {
	Name    string    `json:"name"`
	Size    int       `json:"size"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

// Grant gives one repo one secret until its end.
type Grant struct {
	ID        string    `json:"id"`
	Repo      string    `json:"repo"`
	Name      string    `json:"name"`
	Until     time.Time `json:"until,omitzero"` // zero for no time limit
	UntilStop bool      `json:"until_stop,omitempty"`
	Created   time.Time `json:"created"`
	Source    string    `json:"source"` // user or request
}

// Active reports whether the grant is in force at now.
func (g Grant) Active(now time.Time) bool { return g.Until.IsZero() || now.Before(g.Until) }

// Options configure a Manager.
type Options struct {
	KeyPath    string // the master key, 32 bytes, mode 0600
	StorePath  string // the encrypted secrets
	GrantsPath string // the grants
	Audit      func(actor, action, repo string, detail map[string]any, err error)
	// OnChange is called after a change of the secrets, the grants, or the
	// requests.
	OnChange func()
	// AskTimeout is the wait for the answer to a request, 30 s if zero.
	AskTimeout time.Duration
}

// entry is a secret as the store file holds it. encoding/json writes the
// byte slices as base64.
type entry struct {
	Secret
	Nonce []byte `json:"nonce"`
	Data  []byte `json:"data"`
}

type storeFile struct {
	Version int     `json:"version"`
	Secrets []entry `json:"secrets"`
}

type grantsFile struct {
	Version int     `json:"version"`
	Grants  []Grant `json:"grants"`
}

// Manager holds the store and the grants.
type Manager struct {
	opt  Options
	aead cipher.AEAD

	mu      sync.Mutex
	secrets map[string]entry
	grants  map[string]Grant    // by ID
	pending map[string]*Request // by ID
	denied  map[string]time.Time
	timer   *time.Timer
}

// ValidName reports an error if name is not 1 to 64 characters of A-Z, a-z,
// 0-9, dot, dash, and underscore, or starts with a dot. A name goes into
// file names, shell commands, and environment variables.
func ValidName(name string) error {
	if name == "" || len(name) > maxName || name[0] == '.' {
		return fmt.Errorf("%w: name %q (1 to %d characters, no dot first)", ErrBadInput, name, maxName)
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_') {
			return fmt.Errorf("%w: name %q has the character %q (use A-Z a-z 0-9 . - _)", ErrBadInput, name, c)
		}
	}
	return nil
}

// aad binds a ciphertext to its name, so that a ciphertext copied to
// another name does not decrypt.
func aad(name string) []byte { return []byte("jad/secret/v1\x00" + name) }

// New reads the key, the store, and the grants. It makes a key if there is
// none and the store is empty. It decrypts each secret once, so that a wrong
// key or a changed file stops the daemon at start. It drops the grants that
// ended while no daemon ran.
func New(opt Options) (*Manager, error) {
	if opt.Audit == nil {
		opt.Audit = func(string, string, string, map[string]any, error) {}
	}
	opt.AskTimeout = cmp.Or(opt.AskTimeout, askTimeout)
	m := &Manager{
		opt: opt, secrets: map[string]entry{}, grants: map[string]Grant{},
		pending: map[string]*Request{}, denied: map[string]time.Time{},
	}
	var sf storeFile
	if err := readJSON(opt.StorePath, &sf); err != nil {
		return nil, err
	}
	if sf.Version != 0 && sf.Version != fileVersion {
		return nil, fmt.Errorf("%s: version %d, this jad reads version %d", opt.StorePath, sf.Version, fileVersion)
	}
	key, err := loadKey(opt.KeyPath, len(sf.Secrets) == 0)
	if err != nil {
		return nil, err
	}
	m.aead, err = chacha20poly1305.NewX(key)
	clear(key)
	if err != nil {
		return nil, err
	}
	resealed := false
	for _, e := range sf.Secrets {
		if ValidName(e.Name) != nil {
			return nil, fmt.Errorf("%s: the name %q is not valid", opt.StorePath, e.Name)
		}
		v, err := m.open(e)
		if err != nil {
			var ok bool
			if e, ok = m.reseal(e); !ok {
				return nil, fmt.Errorf("%s: cannot decrypt %q: wrong key or changed file", opt.StorePath, e.Name)
			}
			resealed = true
		}
		clear(v)
		m.secrets[e.Name] = e
	}

	var gf grantsFile
	if err := readJSON(opt.GrantsPath, &gf); err != nil {
		return nil, err
	}
	now := time.Now()
	for _, g := range gf.Grants {
		_, ok := m.secrets[g.Name]
		if !ok || !g.Active(now) {
			opt.Audit("daemon", "secret.expire", g.Repo, grantDetail(g), nil)
			continue
		}
		m.grants[g.ID] = g
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if resealed {
		if err := m.saveStoreLocked(); err != nil {
			return nil, err
		}
		opt.Audit("daemon", "secret.reseal", "", map[string]any{"from": "aditor"}, nil)
	}
	if err := m.saveGrantsLocked(); err != nil {
		return nil, err
	}
	m.scheduleLocked()
	return m, nil
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// loadKey reads the key file. If the file is missing and create is true, it
// writes a new random key.
func loadKey(path string, create bool) ([]byte, error) {
	fi, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if !create {
			return nil, fmt.Errorf("%s is missing, and the store has secrets that only this key decrypts", path)
		}
		key := make([]byte, chacha20poly1305.KeySize)
		_, _ = rand.Read(key)
		if err := fsutil.WriteAtomic(path, key, 0o600); err != nil {
			return nil, err
		}
		return key, nil
	}
	if err != nil {
		return nil, err
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s has mode %o: other users can read it (set 0600)", path, fi.Mode().Perm())
	}
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(key) != chacha20poly1305.KeySize {
		return nil, fmt.Errorf("%s has %d bytes, a key has %d", path, len(key), chacha20poly1305.KeySize)
	}
	return key, nil
}

func (m *Manager) open(e entry) ([]byte, error) {
	if len(e.Nonce) != m.aead.NonceSize() {
		return nil, errors.New("bad nonce")
	}
	return m.aead.Open(nil, e.Nonce, e.Data, aad(e.Name))
}

// Close stops the timer.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.timer != nil {
		m.timer.Stop()
	}
}

func (m *Manager) notify() {
	if m.opt.OnChange != nil {
		m.opt.OnChange()
	}
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func grantDetail(g Grant) map[string]any {
	d := map[string]any{"grant": g.ID, "name": g.Name}
	if !g.Until.IsZero() {
		d["until"] = g.Until.UTC().Format(time.RFC3339)
	}
	if g.UntilStop {
		d["until_stop"] = true
	}
	return d
}

func (m *Manager) saveStoreLocked() error {
	f := storeFile{Version: fileVersion, Secrets: make([]entry, 0, len(m.secrets))}
	for _, e := range m.secrets {
		f.Secrets = append(f.Secrets, e)
	}
	slices.SortFunc(f.Secrets, func(a, b entry) int { return cmp.Compare(a.Name, b.Name) })
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(m.opt.StorePath, append(data, '\n'), 0o600)
}

func (m *Manager) saveGrantsLocked() error {
	f := grantsFile{Version: fileVersion, Grants: make([]Grant, 0, len(m.grants))}
	for _, g := range m.grants {
		f.Grants = append(f.Grants, g)
	}
	slices.SortFunc(f.Grants, func(a, b Grant) int { return cmp.Compare(a.ID, b.ID) })
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(m.opt.GrantsPath, append(data, '\n'), 0o600)
}

// List returns the secrets of the store by name, without their values.
func (m *Manager) List() []Secret {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Secret, 0, len(m.secrets))
	for _, e := range m.secrets {
		out = append(out, e.Secret)
	}
	slices.SortFunc(out, func(a, b Secret) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

// Set adds a secret or replaces its value.
func (m *Manager) Set(name string, value []byte) error {
	if err := ValidName(name); err != nil {
		return err
	}
	if len(value) == 0 || len(value) > MaxValue {
		return fmt.Errorf("%w: the value has %d bytes (1 to %d)", ErrBadInput, len(value), MaxValue)
	}
	nonce := make([]byte, m.aead.NonceSize())
	_, _ = rand.Read(nonce)
	now := time.Now().UTC()
	m.mu.Lock()
	old, replaced := m.secrets[name]
	e := entry{
		Secret: Secret{Name: name, Size: len(value), Created: now, Updated: now},
		Nonce:  nonce,
		Data:   m.aead.Seal(nil, nonce, value, aad(name)),
	}
	if replaced {
		e.Created = old.Created
	}
	m.secrets[name] = e
	err := m.saveStoreLocked()
	if err != nil {
		if replaced {
			m.secrets[name] = old
		} else {
			delete(m.secrets, name)
		}
	}
	m.mu.Unlock()
	m.opt.Audit("user", "secret.set", "", map[string]any{"name": name, "size": len(value), "replaced": replaced}, err)
	if err == nil {
		m.notify()
	}
	return err
}

// Remove deletes a secret and its grants.
func (m *Manager) Remove(name string) error {
	m.mu.Lock()
	e, ok := m.secrets[name]
	if !ok {
		m.mu.Unlock()
		return ErrNoSecret
	}
	delete(m.secrets, name)
	if err := m.saveStoreLocked(); err != nil {
		m.secrets[name] = e
		m.mu.Unlock()
		return err
	}
	var gone []Grant
	for id, g := range m.grants {
		if g.Name == name {
			gone = append(gone, g)
			delete(m.grants, id)
		}
	}
	err := m.saveGrantsLocked()
	m.scheduleLocked()
	m.mu.Unlock()
	m.opt.Audit("user", "secret.remove", "", map[string]any{"name": name, "grants": len(gone)}, err)
	for _, g := range gone {
		m.opt.Audit("user", "secret.revoke", g.Repo, grantDetail(g), err)
	}
	m.notify()
	return err
}

// Value returns the value of a secret for the daemon itself, with no grant.
// The caller must clear the slice after use.
func (m *Manager) Value(name string) ([]byte, error) {
	m.mu.Lock()
	e, ok := m.secrets[name]
	m.mu.Unlock()
	if !ok {
		return nil, ErrNoSecret
	}
	return m.open(e)
}

// Read returns the value of a secret for a repo, if a grant for that repo
// and that secret is in force. The caller must clear the slice after use.
func (m *Manager) Read(repo, name string) ([]byte, error) {
	m.mu.Lock()
	g, ok := m.activeLocked(repo, name, time.Now())
	m.mu.Unlock()
	if !ok {
		m.opt.Audit("guest", "secret.read", repo, map[string]any{"name": name}, ErrNoGrant)
		return nil, ErrNoGrant
	}
	v, err := m.Value(name)
	m.opt.Audit("guest", "secret.read", repo, grantDetail(g), err)
	return v, err
}

func (m *Manager) activeLocked(repo, name string, now time.Time) (Grant, bool) {
	for _, g := range m.grants {
		if g.Repo == repo && g.Name == name && g.Active(now) {
			return g, true
		}
	}
	return Grant{}, false
}

// Grants returns the grants of a repo by name, or of all repos if repo is
// empty.
func (m *Manager) Grants(repo string) []Grant {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	out := []Grant{}
	for _, g := range m.grants {
		if (repo == "" || g.Repo == repo) && g.Active(now) {
			out = append(out, g)
		}
	}
	slices.SortFunc(out, func(a, b Grant) int {
		return cmp.Or(cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.Name, b.Name))
	})
	return out
}

// Grant gives repo the secret name for a lifetime. A repo has at most one
// grant for a secret: a second grant replaces the end of the first.
func (m *Manager) Grant(actor, repo, name, life, source string) (Grant, error) {
	now := time.Now().UTC()
	until, untilStop, err := lifetime.Parse(life, now)
	if err != nil {
		return Grant{}, fmt.Errorf("%w: %w", ErrBadInput, err)
	}
	m.mu.Lock()
	if _, ok := m.secrets[name]; !ok {
		m.mu.Unlock()
		return Grant{}, ErrNoSecret
	}
	g := Grant{ID: newID(), Repo: repo, Name: name, Created: now, Source: source}
	for id, old := range m.grants {
		if old.Repo == repo && old.Name == name {
			g.ID, g.Created = old.ID, old.Created
			delete(m.grants, id)
		}
	}
	g.Until, g.UntilStop = until, untilStop
	m.grants[g.ID] = g
	err = m.saveGrantsLocked()
	m.scheduleLocked()
	m.mu.Unlock()
	m.opt.Audit(actor, "secret.grant", repo, grantDetail(g), err)
	m.notify()
	return g, err
}

// Extend gives a grant of repo a new end, counted from now.
func (m *Manager) Extend(repo, id, life string) (Grant, error) {
	m.mu.Lock()
	g, ok := m.grants[id]
	m.mu.Unlock()
	if !ok || g.Repo != repo {
		return Grant{}, ErrNoGrant
	}
	return m.Grant("user", repo, g.Name, life, g.Source)
}

// Revoke ends a grant of repo now.
func (m *Manager) Revoke(repo, id string) error {
	found := false
	m.removeWhere("user", "secret.revoke", func(g Grant) bool {
		if g.ID == id && g.Repo == repo {
			found = true
			return true
		}
		return false
	})
	if !found {
		return ErrNoGrant
	}
	return nil
}

// EndRepo removes the grants of the repo that end when its container stops.
func (m *Manager) EndRepo(repo string) {
	m.removeWhere("daemon", "secret.expire", func(g Grant) bool { return g.Repo == repo && g.UntilStop })
}

// KeepStopGrants removes the grants that end when a container stops, except
// those of the repos in running.
func (m *Manager) KeepStopGrants(running map[string]bool) {
	m.removeWhere("daemon", "secret.expire", func(g Grant) bool { return g.UntilStop && !running[g.Repo] })
}

// RemoveRepo removes all grants of a repo.
func (m *Manager) RemoveRepo(repo string) {
	m.removeWhere("daemon", "secret.revoke", func(g Grant) bool { return g.Repo == repo })
}

func (m *Manager) removeWhere(actor, action string, drop func(Grant) bool) {
	m.mu.Lock()
	var gone []Grant
	for id, g := range m.grants {
		if drop(g) {
			gone = append(gone, g)
			delete(m.grants, id)
		}
	}
	if len(gone) == 0 {
		m.mu.Unlock()
		return
	}
	err := m.saveGrantsLocked()
	m.scheduleLocked()
	m.mu.Unlock()
	for _, g := range gone {
		m.opt.Audit(actor, action, g.Repo, grantDetail(g), err)
	}
	m.notify()
}

// scheduleLocked sets the timer to the next end of a grant.
func (m *Manager) scheduleLocked() {
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
	var next time.Time
	for _, g := range m.grants {
		if !g.Until.IsZero() && (next.IsZero() || g.Until.Before(next)) {
			next = g.Until
		}
	}
	if !next.IsZero() {
		m.timer = time.AfterFunc(max(time.Until(next), 0), m.expire)
	}
}

// expire removes the grants that ended. A grant is out of force at its end
// also before this runs: Read checks it.
func (m *Manager) expire() {
	now := time.Now()
	m.removeWhere("daemon", "secret.expire", func(g Grant) bool { return !g.Active(now) })
	m.mu.Lock()
	m.scheduleLocked()
	m.mu.Unlock()
}
