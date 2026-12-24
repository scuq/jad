// Package registry holds the repos that the user registered with jad. It
// is the only source of repo settings: a file in a repo never changes them,
// because the agent can write every file in the repo.
package registry

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/scuq/jad/internal/fsutil"
)

// GitMode controls the access of the container to the .git directory.
type GitMode string

// The git modes.
const (
	// GitReadOnly mounts .git read-only.
	GitReadOnly GitMode = "read-only"
	// GitGuarded mounts .git/hooks and .git/config read-only, so an agent
	// cannot plant a hook or a filter that runs later on the host.
	GitGuarded GitMode = "guarded"
	// GitReadWrite gives full access.
	GitReadWrite GitMode = "read-write"
)

// Repo is one registered repo.
type Repo struct {
	ID      string    `json:"id"`
	Path    string    `json:"path"`
	Name    string    `json:"name"`
	Added   time.Time `json:"added"`
	GitMode GitMode   `json:"git_mode"`
	Image   string    `json:"image,omitempty"`
	Memory  string    `json:"memory,omitempty"`
	CPUs    string    `json:"cpus,omitempty"`
	// ChatMode is the permission mode of a new chat. Empty is auto.
	ChatMode string `json:"chat_mode,omitempty"`
	// NoSkills turns off the mount of the host skills (ADR-009).
	NoSkills bool `json:"no_skills,omitempty"`
	// Host runs the repo on the host, without a container (ADR-014). It is
	// set at the add and does not change.
	Host bool `json:"host,omitempty"`
	// Logins name the secrets with the logins of the agents, by agent:
	// claude or codex.
	// TestOf is, for a test container, the ID of its repo (ADR-024). Only
	// that repo reaches the test container, through ssh and TestPorts.
	TestOf string `json:"test_of,omitempty"`
	// Until is the end of a test container: the daemon then removes it.
	Until time.Time `json:"until,omitzero"`
	// TestPorts are the ports of a test container that its repo reaches,
	// besides ssh.
	TestPorts []int `json:"test_ports,omitempty"`
	// TestPodman gives a test container the podman mode (ADR-026): podman
	// runs in it. Only a test container has it.
	TestPodman bool             `json:"test_podman,omitempty"`
	Logins     map[string]Login `json:"logins,omitempty"`
}

// Login names the secret that holds the login of an agent.
type Login struct {
	Kind   string `json:"kind"`   // how the agent gets the value
	Secret string `json:"secret"` // the name in the secret store
}

// Errors of the registry.
var (
	ErrNotFound = errors.New("no such repo")
	ErrBadPath  = errors.New("path is not usable as a repo")
)

// IDLength is the number of hex characters in a repo ID.
const IDLength = 12

const fileVersion = 1

type fileData struct {
	Version int    `json:"version"`
	Repos   []Repo `json:"repos"`
}

// Store is the registry, kept in one JSON file.
type Store struct {
	path string
	home string

	mu    sync.Mutex
	repos map[string]Repo
}

// Open reads the registry at path. Repos must be below home.
func Open(path, home string) (*Store, error) {
	canonHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return nil, err
	}
	s := &Store{path: path, home: canonHome, repos: map[string]Repo{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var f fileData
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if f.Version != fileVersion {
		return nil, fmt.Errorf("%s: version %d, this jad reads version %d", path, f.Version, fileVersion)
	}
	for _, r := range f.Repos {
		s.repos[r.ID] = r
	}
	return s, nil
}

// Identity returns the ID and the canonical path of a directory. The ID is
// the first 12 hex characters of the SHA-256 of the canonical path, so two
// spellings of one directory give one ID.
func Identity(path string) (id, canon string, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrBadPath, err)
	}
	canon, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrBadPath, err)
	}
	sum := sha256.Sum256([]byte(canon))
	return hex.EncodeToString(sum[:])[:IDLength], canon, nil
}

// Add registers the directory at path. If it is registered already, Add
// returns the repo and false.
func (s *Store) Add(path string) (Repo, bool, error) { return s.AddAs(path, false) }

// AddAs registers a directory as a container repo, or with host as a host
// repo (ADR-014). A directory that is a repo of the other runtime is an
// error: the runtime does not change.
func (s *Store) AddAs(path string, host bool) (Repo, bool, error) {
	id, canon, err := Identity(path)
	if err != nil {
		return Repo{}, false, err
	}
	st, err := os.Stat(canon)
	if err != nil || !st.IsDir() {
		return Repo{}, false, fmt.Errorf("%w: %s is not a directory", ErrBadPath, canon)
	}
	rel, err := filepath.Rel(s.home, canon)
	switch {
	case err != nil || rel == ".." || strings.HasPrefix(rel, "../"):
		return Repo{}, false, fmt.Errorf("%w: %s is not below the home directory %s", ErrBadPath, canon, s.home)
	case rel == ".":
		return Repo{}, false, fmt.Errorf("%w: %s is the home directory", ErrBadPath, canon)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.repos[id]; ok {
		if r.Host != host {
			return Repo{}, false, fmt.Errorf("%w: %s is a repo already, with the other runtime: remove it first", ErrBadPath, canon)
		}
		return r, false, nil
	}
	r := Repo{
		ID: id, Path: canon, Name: filepath.Base(canon),
		Added: time.Now().UTC().Truncate(time.Second), GitMode: GitGuarded, Host: host,
	}
	s.repos[id] = r
	if err := s.save(); err != nil {
		delete(s.repos, id)
		return Repo{}, false, err
	}
	return r, true, nil
}

// Get returns the repo with the ID.
func (s *Store) Get(id string) (Repo, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.repos[id]
	return r, ok
}

// List returns all repos, ordered by name and then by ID.
func (s *Store) List() []Repo {
	s.mu.Lock()
	out := make([]Repo, 0, len(s.repos))
	for _, r := range s.repos {
		out = append(out, r)
	}
	s.mu.Unlock()
	slices.SortFunc(out, func(a, b Repo) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// SetLogin sets the login of an agent of the repo, or removes it if l is
// nil.
func (s *Store) SetLogin(id, agent string, l *Login) (Repo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.repos[id]
	if !ok {
		return Repo{}, ErrNotFound
	}
	old := r.Logins
	r.Logins = maps.Clone(old)
	if l == nil {
		delete(r.Logins, agent)
	} else {
		if r.Logins == nil {
			r.Logins = map[string]Login{}
		}
		r.Logins[agent] = *l
	}
	if len(r.Logins) == 0 {
		r.Logins = nil
	}
	s.repos[id] = r
	if err := s.save(); err != nil {
		r.Logins = old
		s.repos[id] = r
		return Repo{}, err
	}
	return r, nil
}

// Remove unregisters the repo. It does not touch the directory.
func (s *Store) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.repos[id]
	if !ok {
		return ErrNotFound
	}
	delete(s.repos, id)
	if err := s.save(); err != nil {
		s.repos[id] = r
		return err
	}
	return nil
}

// save writes the registry. The caller holds mu.
func (s *Store) save() error {
	f := fileData{Version: fileVersion, Repos: make([]Repo, 0, len(s.repos))}
	for _, r := range s.repos {
		f.Repos = append(f.Repos, r)
	}
	slices.SortFunc(f.Repos, func(a, b Repo) int { return cmp.Compare(a.ID, b.ID) })
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(s.path, append(data, '\n'), 0o600)
}

var slugStrip = regexp.MustCompile(`[^A-Za-z0-9._]+`)

// Slug makes a name safe for a container name or a hostname: letters,
// digits, dot, and underscore, joined by dashes, 24 characters at most.
func Slug(name string) string {
	s := strings.Trim(slugStrip.ReplaceAllString(name, "-"), "-.")
	if len(s) > 24 {
		s = strings.TrimRight(s[:24], "-.")
	}
	return s
}

// ErrBadGitMode reports a git mode that is not read-only, guarded, or
// read-write.
var ErrBadGitMode = errors.New("bad git mode")

// GitModes are the git modes, from the least access to the most.
var GitModes = []GitMode{GitReadOnly, GitGuarded, GitReadWrite}

// Effective returns the mode that the container gets: guarded for an
// unknown mode.
func (m GitMode) Effective() GitMode {
	if slices.Contains(GitModes, m) {
		return m
	}
	return GitGuarded
}

// ErrBadChatMode reports a chat mode that the chat does not offer.
var ErrBadChatMode = errors.New("bad chat mode")

// ChatModes are the permission modes that a new chat can start in. The chat
// offers no mode that skips the prompts (ADR-011).
var ChatModes = []string{"default", "acceptEdits", "plan", "auto"}

// DefaultChatMode is the mode of a new chat in a repo with no chat mode.
const DefaultChatMode = "auto"

// StartChatMode returns the permission mode of a new chat in the repo.
func (r Repo) StartChatMode() string {
	if slices.Contains(ChatModes, r.ChatMode) {
		return r.ChatMode
	}
	return DefaultChatMode
}

// SetChatMode sets the permission mode of the new chats of the repo.
func (s *Store) SetChatMode(id, m string) (Repo, error) {
	if !slices.Contains(ChatModes, m) {
		return Repo{}, fmt.Errorf("%w: %q (use default, acceptEdits, plan, or auto)", ErrBadChatMode, m)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.repos[id]
	if !ok {
		return Repo{}, ErrNotFound
	}
	old := r.ChatMode
	r.ChatMode = m
	s.repos[id] = r
	if err := s.save(); err != nil {
		r.ChatMode = old
		s.repos[id] = r
		return Repo{}, err
	}
	return r, nil
}

// SetSkills turns the mount of the host skills on or off. It applies at the
// next start.
func (s *Store) SetSkills(id string, on bool) (Repo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.repos[id]
	if !ok {
		return Repo{}, ErrNotFound
	}
	old := r.NoSkills
	r.NoSkills = !on
	s.repos[id] = r
	if err := s.save(); err != nil {
		r.NoSkills = old
		s.repos[id] = r
		return Repo{}, err
	}
	return r, nil
}

// SetGitMode sets the git mode of the repo. It applies at the next start.
func (s *Store) SetGitMode(id string, m GitMode) (Repo, error) {
	if !slices.Contains(GitModes, m) {
		return Repo{}, fmt.Errorf("%w: %q (use read-only, guarded, or read-write)", ErrBadGitMode, m)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.repos[id]
	if !ok {
		return Repo{}, ErrNotFound
	}
	old := r.GitMode
	r.GitMode = m
	s.repos[id] = r
	if err := s.save(); err != nil {
		r.GitMode = old
		s.repos[id] = r
		return Repo{}, err
	}
	return r, nil
}

// AddTest registers a test container of the repo parent, with dir as its
// work directory. dir must be a new directory below the home directory.
func (s *Store) AddTest(dir, name, parent string, until time.Time, ports []int, podman bool) (Repo, error) {
	return s.addTest(dir, name, parent, until, ports, podman)
}

func (s *Store) addTest(dir, name, parent string, until time.Time, ports []int, podman bool) (Repo, error) {
	id, canon, err := Identity(dir)
	if err != nil {
		return Repo{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.repos[parent]
	if !ok {
		return Repo{}, ErrNotFound
	}
	if _, ok := s.repos[id]; ok {
		return Repo{}, fmt.Errorf("%w: %s is a repo already", ErrBadPath, canon)
	}
	r := Repo{
		ID: id, Path: canon, Name: name, Added: time.Now().UTC().Truncate(time.Second),
		GitMode: GitReadWrite, NoSkills: true, TestOf: parent, Image: p.Image, Memory: p.Memory, CPUs: p.CPUs, Until: until.UTC(), TestPorts: slices.Clone(ports), TestPodman: podman,
	}
	s.repos[id] = r
	if err := s.save(); err != nil {
		delete(s.repos, id)
		return Repo{}, err
	}
	return r, nil
}

// SetUntil gives a test container a new end.
func (s *Store) SetUntil(id string, until time.Time) (Repo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.repos[id]
	if !ok || r.TestOf == "" {
		return Repo{}, ErrNotFound
	}
	old := r.Until
	r.Until = until.UTC()
	s.repos[id] = r
	if err := s.save(); err != nil {
		r.Until = old
		s.repos[id] = r
		return Repo{}, err
	}
	return r, nil
}

// Tests returns the test containers of the repo parent.
func (s *Store) Tests(parent string) []Repo {
	var out []Repo
	for _, r := range s.List() {
		if r.TestOf == parent {
			out = append(out, r)
		}
	}
	return out
}
