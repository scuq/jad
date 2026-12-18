// Package paths gives the host directories of aditor.
package paths

import (
	"errors"
	"os"
	"path/filepath"
)

// Paths are the directories of aditor on the host. Tests fill the struct
// with temporary directories.
type Paths struct {
	State   string // repos, audit log, guest binary, scratch directories
	Runtime string // sockets, below XDG_RUNTIME_DIR
	Config  string // the secret store and the master key
	Home    string // the home directory of the user; repos must be below it
}

// Resolve reads the XDG variables. XDG_RUNTIME_DIR is necessary: without a
// systemd user session there is no place for the sockets.
func Resolve() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}
	rt := os.Getenv("XDG_RUNTIME_DIR")
	if rt == "" {
		return Paths{}, errors.New("XDG_RUNTIME_DIR is not set: aditor needs a systemd user session")
	}
	return Paths{
		State:   filepath.Join(xdg("XDG_STATE_HOME", home, ".local/state"), "aditor"),
		Runtime: filepath.Join(rt, "aditor"),
		Config:  filepath.Join(xdg("XDG_CONFIG_HOME", home, ".config"), "aditor"),
		Home:    home,
	}, nil
}

func xdg(name, home, def string) string {
	if v := os.Getenv(name); filepath.IsAbs(v) {
		return v
	}
	return filepath.Join(home, def)
}

// DaemonSocket is the control socket of the daemon for the CLI.
func (p Paths) DaemonSocket() string { return filepath.Join(p.Runtime, "daemon.sock") }

// Instance is the directory of the sockets of one repo container. The
// container mounts it read-only at /run/aditor.
func (p Paths) Instance(id string) string { return filepath.Join(p.Runtime, "i", id) }

// Registry is the file with the registered repos.
func (p Paths) Registry() string { return filepath.Join(p.State, "repos.json") }

// Audit is the append-only audit log.
func (p Paths) Audit() string { return filepath.Join(p.State, "audit.jsonl") }

// EgressRules is the file with the egress rules of the repos.
func (p Paths) EgressRules() string { return filepath.Join(p.State, "egress.json") }

// Logins is the file with the logins of the agents for all repos. It holds
// the names of secrets, no value.
func (p Paths) Logins() string { return filepath.Join(p.State, "logins.json") }

// EgressDefaults is the file with the egress rules for all repos. The user
// edits it. The daemon makes it at its first start.
func (p Paths) EgressDefaults() string { return filepath.Join(p.Config, "egress-default.txt") }

// ImageOverlay is the build context of the local layer on top of the
// image (ADR-007). A folder grant never reaches it, because it is below
// Config.
func (p Paths) ImageOverlay() string { return filepath.Join(p.Config, "image") }

// TLS is the directory of the local CA of the web interface.
func (p Paths) TLS() string { return filepath.Join(p.Config, "tls") }

// SecretKey is the master key of the secret store.
func (p Paths) SecretKey() string { return filepath.Join(p.Config, "secret.key") }

// SecretStore holds the encrypted secrets.
func (p Paths) SecretStore() string { return filepath.Join(p.Config, "secrets.json") }

// SecretGrants holds the grants of secrets to repos.
func (p Paths) SecretGrants() string { return filepath.Join(p.State, "secret-grants.json") }

// OpenPage is the page that aditor open gives the browser. It holds a
// one-time ticket, so the ticket is not in the argv of the browser.
func (p Paths) OpenPage() string { return filepath.Join(p.Runtime, "open.html") }

// Guest is the aditor-guest binary with the given hash.
func (p Paths) Guest(hash string) string {
	return filepath.Join(p.State, "guest", "aditor-guest-"+hash)
}

// RepoState is the host directory of one repo, outside the repo.
func (p Paths) RepoState(id string) string { return filepath.Join(p.State, "repos", id) }

// Scratch is the directory that the host and the container share at
// /scratch. It is outside the repo, so nothing in it goes into git.
func (p Paths) Scratch(id string) string { return filepath.Join(p.RepoState(id), "scratch") }

// FolderGrants is the file of the host folder grants.
func (p Paths) FolderGrants() string { return filepath.Join(p.State, "folder-grants.json") }

// Folders is the directory of the folder mounts of a repo. It is a shared
// mount point in the mount namespace of rootless podman.
func (p Paths) Folders(id string) string { return filepath.Join(p.RepoState(id), "folders") }
