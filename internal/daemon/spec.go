package daemon

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/scuq/aditor/internal/folder"
	"github.com/scuq/aditor/internal/guestbin"
	"github.com/scuq/aditor/internal/podman"
	"github.com/scuq/aditor/internal/registry"
)

// Paths in the container.
const (
	WorkDir    = "/work"
	GuestBin   = "/usr/local/bin/aditor-guest"
	CredsBin   = "/usr/local/bin/creds"
	RequestBin = "/usr/local/bin/request"
	RunDir     = "/run/aditor"
	ScratchDir = "/scratch"
	// ProxyURL is the listener of the guest that leads to the egress socket.
	ProxyURL = "http://127.0.0.1:3128"
)

// ContainerName is the container of a repo, for example
// "aditor-chalk-0123456789ab". The labels, not the name, decide ownership.
// The name lets a human read podman ps.
func ContainerName(r registry.Repo) string {
	if s := registry.Slug(r.Name); s != "" {
		return "aditor-" + s + "-" + r.ID
	}
	return "aditor-" + r.ID
}

// HomeVolume is the volume of the home directory of a repo container. Each
// repo has its own: an agent in one repo cannot change the settings, the
// login, or the history of an agent in a different repo.
func HomeVolume(id string) string { return "aditor-home-" + id }

func (d *Daemon) spec(r registry.Repo, name, image, home string) (podman.Spec, error) {
	mounts := []podman.Mount{
		{Source: r.Path, Dest: WorkDir},
		{Source: d.guestPath, Dest: GuestBin, ReadOnly: true},
		// The guest picks the command from the name it runs under.
		{Source: d.guestPath, Dest: CredsBin, ReadOnly: true},
		{Source: d.guestPath, Dest: RequestBin, ReadOnly: true},
		// Read-only, so a process in the container cannot replace a socket
		// with a link to a different socket of the host.
		{Source: d.opt.Paths.Instance(r.ID), Dest: RunDir, ReadOnly: true},
		{Volume: true, Source: HomeVolume(r.ID), Dest: home},
		{Source: d.opt.Paths.Scratch(r.ID), Dest: ScratchDir},
		// rslave: each later folder grant shows in the container that runs.
		{Source: d.opt.Paths.Folders(r.ID), Dest: folder.Dir, ReadOnly: true, Propagation: "rslave"},
	}
	gm, err := gitMounts(r)
	if err != nil {
		return podman.Spec{}, err
	}
	mounts = append(mounts, gm...)
	host := registry.Slug(r.Name)
	if host == "" {
		host = "aditor"
	}
	return podman.Spec{
		Name: name, Hostname: host, Image: image,
		Entrypoint: GuestBin, Command: []string{"run"},
		Workdir: WorkDir, Mounts: mounts,
		// exec stays: build tools run binaries from /tmp.
		Tmpfs: []podman.Tmpfs{{Dest: "/tmp", Options: "rw,nosuid,nodev,exec,size=1g"}},
		Env: []string{
			"HTTPS_PROXY=" + ProxyURL, "https_proxy=" + ProxyURL,
			"HTTP_PROXY=" + ProxyURL, "http_proxy=" + ProxyURL,
			"NO_PROXY=localhost,127.0.0.1,::1", "no_proxy=localhost,127.0.0.1,::1",
			"TERM=xterm-256color", "COLORTERM=truecolor",
			// No telemetry, error reports, or update checks: each is one
			// more host that the user must allow.
			"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
			"ADITOR_REPO=" + r.ID,
		},
		Labels: map[string]string{
			podman.LabelManaged: "true",
			podman.LabelRepo:    r.ID,
			podman.LabelPath:    r.Path,
			podman.LabelGuest:   guestbin.Hash(),
			podman.LabelGitMode: string(r.GitMode.Effective()),
		},
		PidsLimit: 4096,
		Memory:    r.Memory,
		CPUs:      r.CPUs,
	}, nil
}

// gitMounts returns the mounts of the git mode of the repo. A .git file
// (a worktree or a submodule) gets no mount: its git directory is outside
// the repo, so git does not work in the container.
func gitMounts(r registry.Repo) ([]podman.Mount, error) {
	dotgit := filepath.Join(r.Path, ".git")
	st, err := os.Lstat(dotgit)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !st.IsDir()) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	switch r.GitMode.Effective() {
	case registry.GitReadWrite:
		return nil, nil
	case registry.GitReadOnly:
		return []podman.Mount{{Source: dotgit, Dest: WorkDir + "/.git", ReadOnly: true}}, nil
	}
	// Guarded. git creates hooks/ in each new
	// repo. Without it, the agent could make the directory.
	hooks := filepath.Join(dotgit, "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		return nil, err
	}
	m := []podman.Mount{{Source: hooks, Dest: WorkDir + "/.git/hooks", ReadOnly: true}}
	if _, err := os.Stat(filepath.Join(dotgit, "config")); err == nil {
		m = append(m, podman.Mount{Source: filepath.Join(dotgit, "config"), Dest: WorkDir + "/.git/config", ReadOnly: true})
	}
	return m, nil
}
