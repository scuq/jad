package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/scuq/jad/internal/registry"
)

// ErrHostRepo is an action that a host repo does not have (ADR-014).
var ErrHostRepo = errors.New("a host repo runs without a container")

// HostRunner starts and finds the guests of host repos (ADR-014). Each guest
// is a systemd user unit, so it runs on through a restart of the daemon,
// like a container.
type HostRunner interface {
	// Start starts argv as the unit, with the environment env and the
	// working directory dir.
	Start(ctx context.Context, unit string, argv, env []string, dir string) error
	// State returns whether the unit runs, and its main process ID.
	State(ctx context.Context, unit string) (running bool, pid int, err error)
	// Stop stops the unit and all its processes. A unit that does not run
	// is not an error.
	Stop(ctx context.Context, unit string) error
	// List returns the units of host repos that run.
	List(ctx context.Context) ([]string, error)
	// Program returns the path of the program that the unit runs, or ""
	// if the unit is not loaded.
	Program(ctx context.Context, unit string) (string, error)
}

// hostUnitPrefix starts the name of each unit of a host repo.
const hostUnitPrefix = "jad-host-"

// HostUnit is the systemd user unit of a host repo.
func HostUnit(id string) string { return hostUnitPrefix + id + ".service" }

// hostUnitRepo returns the repo ID of a unit name, or "".
func hostUnitRepo(unit string) string {
	id, ok := strings.CutPrefix(strings.TrimSuffix(unit, ".service"), hostUnitPrefix)
	if !ok || len(id) != registry.IDLength {
		return ""
	}
	return id
}

// Systemd is the HostRunner of the systemd user manager.
type Systemd struct{}

func (Systemd) run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

// Start implements HostRunner.
func (s Systemd) Start(ctx context.Context, unit string, argv, env []string, dir string) error {
	// A unit of the same name that failed stays loaded and blocks the name.
	_, _ = s.run(ctx, "systemctl", "--user", "reset-failed", unit)
	args := []string{"--user", "--unit=" + unit, "--collect", "--quiet",
		"--property=Type=exec", "--working-directory=" + dir}
	for _, e := range env {
		args = append(args, "--setenv="+e)
	}
	_, err := s.run(ctx, "systemd-run", append(append(args, "--"), argv...)...)
	return err
}

// State implements HostRunner.
func (s Systemd) State(ctx context.Context, unit string) (bool, int, error) {
	out, err := s.run(ctx, "systemctl", "--user", "show", unit, "--property=ActiveState,MainPID")
	if err != nil {
		return false, 0, err
	}
	var active string
	var pid int
	for l := range strings.SplitSeq(out, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
		switch k {
		case "ActiveState":
			active = v
		case "MainPID":
			pid, _ = strconv.Atoi(v)
		}
	}
	running := active == "active" && pid > 0
	if !running {
		pid = 0
	}
	return running, pid, nil
}

// Stop implements HostRunner.
func (s Systemd) Stop(ctx context.Context, unit string) error {
	_, err := s.run(ctx, "systemctl", "--user", "stop", unit)
	if err != nil && strings.Contains(err.Error(), "not loaded") {
		return nil
	}
	return err
}

// List implements HostRunner.
func (s Systemd) List(ctx context.Context) ([]string, error) {
	out, err := s.run(ctx, "systemctl", "--user", "list-units", "--type=service", "--state=active",
		"--plain", "--no-legend", hostUnitPrefix+"*")
	if err != nil {
		return nil, err
	}
	var units []string
	for l := range strings.SplitSeq(out, "\n") {
		if f := strings.Fields(l); len(f) > 0 && hostUnitRepo(f[0]) != "" {
			units = append(units, f[0])
		}
	}
	return units, nil
}

// Program implements HostRunner.
func (s Systemd) Program(ctx context.Context, unit string) (string, error) {
	out, err := s.run(ctx, "systemctl", "--user", "show", unit, "--property=ExecStart")
	if err != nil {
		return "", err
	}
	return parseExecStart(out), nil
}

// parseExecStart returns the path of the first command in the output of
// "systemctl show --property=ExecStart", or "".
func parseExecStart(out string) string {
	_, rest, ok := strings.Cut(out, "path=")
	if !ok {
		return ""
	}
	path, _, _ := strings.Cut(rest, " ;")
	return strings.TrimSpace(path)
}

// startHost starts the guest of a host repo. The caller holds the repo lock.
func (d *Daemon) startHost(ctx context.Context, r registry.Repo) error {
	unit := HostUnit(r.ID)
	running, pid, err := d.opt.Host.State(ctx, unit)
	if err != nil {
		return err
	}
	if running {
		_, err := d.attachHost(r.ID, pid)
		return err
	}
	// The sockets must exist before the guest starts.
	in, err := d.attachHost(r.ID, 0)
	if err != nil {
		return err
	}
	// creds and request: the guest binary under these names, first in the
	// PATH of the sessions.
	bin := filepath.Join(in.dir, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		d.detach(r.ID)
		return err
	}
	for _, name := range []string{"creds", "request"} {
		_ = os.Remove(filepath.Join(bin, name))
		if err := os.Symlink(d.guestPath, filepath.Join(bin, name)); err != nil {
			d.detach(r.ID)
			return err
		}
	}
	argv := []string{d.guestPath, "run-host", in.dir, r.Path}
	env := []string{"JAD_REPO=" + r.ID, "TERM=xterm-256color", "COLORTERM=truecolor"}
	if err := d.opt.Host.Start(ctx, unit, argv, env, r.Path); err != nil {
		d.detach(r.ID)
		d.record("user", "repo.start", r.ID, map[string]any{"host": true}, err)
		return err
	}
	if running, pid, err := d.opt.Host.State(ctx, unit); err == nil && running {
		d.setPid(r.ID, pid)
	}
	d.record("user", "repo.start", r.ID, map[string]any{"host": true, "unit": unit}, nil)
	d.changed(TopicRepos)
	go d.reopen(r.ID)
	return nil
}

// attachHost opens the sockets of a host repo, as attach does for a
// container.
func (d *Daemon) attachHost(id string, pid int) (*instance, error) {
	in, err := d.attach(id, HostUnit(id), pid)
	if err != nil {
		return nil, err
	}
	in.mu.Lock()
	in.host = true
	in.mu.Unlock()
	return in, nil
}

// peerPid returns the process ID that may connect to ctl.sock of the
// instance: process 1 of the container, or the main process of the unit.
func (d *Daemon) peerPid(in *instance) int {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	in.mu.Lock()
	host, name := in.host, in.container
	in.mu.Unlock()
	if host {
		if running, pid, err := d.opt.Host.State(ctx, name); err == nil && running {
			return pid
		}
		return 0
	}
	if info, err := d.opt.Runtime.Inspect(ctx, name); err == nil && info.Running {
		return info.Pid
	}
	return 0
}

// hostRunning returns the IDs of the host repos whose units run.
func (d *Daemon) hostRunning(ctx context.Context) (map[string]bool, error) {
	out := map[string]bool{}
	hasHost := false
	for _, r := range d.reg.List() {
		hasHost = hasHost || r.Host
	}
	if !hasHost {
		return out, nil
	}
	units, err := d.opt.Host.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range units {
		if id := hostUnitRepo(u); id != "" {
			out[id] = true
		}
	}
	return out, nil
}
