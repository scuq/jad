package podman

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// CLI drives the podman command.
type CLI struct {
	Exe string // the podman executable
	// Scope starts each container through "systemd-run --user --scope".
	// conmon, the monitor process of a container, stays in the cgroup of
	// the process that starts the container. Without its own scope, a stop
	// of the daemon unit kills conmon, and with it the container
	// (docs/spikes.md).
	Scope bool
}

// NewCLI returns the runtime for the daemon.
func NewCLI() *CLI { return &CLI{Exe: "podman", Scope: true} }

func (c *CLI) run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, c.Exe, args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("podman %s: %s", args[0], msg)
	}
	return out.String(), nil
}

// Create implements Runtime.
func (c *CLI) Create(ctx context.Context, argv []string) error {
	name, args := c.Exe, argv
	if c.Scope {
		name = "systemd-run"
		args = append([]string{"--user", "--scope", "--quiet", "--collect", "--", c.Exe}, argv...)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("podman run: %s", msg)
	}
	return nil
}

// Inspect implements Runtime.
func (c *CLI) Inspect(ctx context.Context, name string) (Info, error) {
	out, err := c.run(ctx, "container", "inspect", name)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such container") {
			return Info{}, ErrNotFound
		}
		return Info{}, err
	}
	var raw []struct {
		Name  string
		State struct {
			Status  string
			Running bool
			Pid     int
		}
		Config struct {
			Labels map[string]string
		}
	}
	if err := json.Unmarshal([]byte(out), &raw); err != nil || len(raw) != 1 {
		return Info{}, fmt.Errorf("podman container inspect %s: unexpected output", name)
	}
	r := raw[0]
	return Info{
		Name: r.Name, State: r.State.Status, Running: r.State.Running,
		Pid: r.State.Pid, Labels: r.Config.Labels,
	}, nil
}

// List implements Runtime.
func (c *CLI) List(ctx context.Context, labels map[string]string) ([]Container, error) {
	args := []string{"ps", "--all", "--format", "json"}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		args = append(args, "--filter", "label="+k+"="+labels[k])
	}
	out, err := c.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	var raw []struct {
		Names  []string
		State  string
		Labels map[string]string
	}
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return nil, fmt.Errorf("podman ps: unexpected output: %w", err)
	}
	list := make([]Container, 0, len(raw))
	for _, r := range raw {
		if len(r.Names) == 0 {
			continue
		}
		list = append(list, Container{Name: r.Names[0], State: r.State, Labels: r.Labels})
	}
	return list, nil
}

// Stop implements Runtime.
func (c *CLI) Stop(ctx context.Context, name string, timeout time.Duration) error {
	_, err := c.run(ctx, "stop", "--ignore", "--time", strconv.Itoa(int(timeout.Seconds())), name)
	return err
}

// Remove implements Runtime.
func (c *CLI) Remove(ctx context.Context, name string) error {
	_, err := c.run(ctx, "rm", "--force", "--ignore", name)
	return err
}

// ImageExists implements Runtime.
func (c *CLI) ImageExists(ctx context.Context, ref string) (bool, error) {
	err := exec.CommandContext(ctx, c.Exe, "image", "exists", ref).Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return false, nil
	}
	return false, fmt.Errorf("podman image exists: %w", err)
}

// ImageHome implements Runtime.
func (c *CLI) ImageHome(ctx context.Context, ref string) (string, error) {
	out, err := c.run(ctx, "image", "inspect", "--format", "{{json .Config.Env}}", ref)
	if err != nil {
		return "", err
	}
	var env []string
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		return "", fmt.Errorf("podman image inspect %s: unexpected output", ref)
	}
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, "HOME="); ok && filepath.IsAbs(v) {
			return v, nil
		}
	}
	return "/home/jad", nil
}

// VolumeRemove implements Runtime.
func (c *CLI) VolumeRemove(ctx context.Context, name string) error {
	_, err := c.run(ctx, "volume", "rm", "--force", name)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "no such volume") {
		return nil
	}
	return err
}

// VolumeCopy implements Runtime. It pipes "podman volume export" into
// "podman volume import", and removes dst again if the copy fails.
func (c *CLI) VolumeCopy(ctx context.Context, src, dst string) (bool, error) {
	if ok, err := c.volumeExists(ctx, src); err != nil || !ok {
		return false, err
	}
	if ok, err := c.volumeExists(ctx, dst); err != nil {
		return false, err
	} else if ok {
		from, err := c.run(ctx, "volume", "inspect", "--format", `{{index .Labels "`+LabelCopyOf+`"}}`, dst)
		if err != nil || strings.TrimSpace(from) != src {
			return false, err
		}
		if err := c.VolumeRemove(ctx, dst); err != nil {
			return false, err
		}
	}
	if _, err := c.run(ctx, "volume", "create", "--label", LabelCopyOf+"="+src, dst); err != nil {
		return false, err
	}
	exp := exec.CommandContext(ctx, c.Exe, "volume", "export", src)
	imp := exec.CommandContext(ctx, c.Exe, "volume", "import", dst, "-")
	var errb bytes.Buffer
	exp.Stderr, imp.Stderr = &errb, &errb
	pipe, err := exp.StdoutPipe()
	if err == nil {
		imp.Stdin = pipe
		err = exp.Start()
	}
	if err == nil {
		err = imp.Run()
		if werr := exp.Wait(); err == nil {
			err = werr
		}
	}
	if err != nil {
		_ = c.VolumeRemove(context.WithoutCancel(ctx), dst)
		return false, fmt.Errorf("podman volume copy %s to %s: %v: %s", src, dst, err, strings.TrimSpace(errb.String()))
	}
	return true, nil
}

func (c *CLI) volumeExists(ctx context.Context, name string) (bool, error) {
	err := exec.CommandContext(ctx, c.Exe, "volume", "exists", name).Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

// Build builds the image ref from the Containerfile in dir, with dir as the
// context, and writes the output of podman to out.
func (c *CLI) Build(ctx context.Context, dir, ref string, labels, buildArgs map[string]string, noCache bool, out io.Writer) error {
	args := []string{"build", "--tag", ref, "--file", filepath.Join(dir, "Containerfile")}
	if noCache {
		args = append(args, "--no-cache")
	}
	for _, k := range sortedKeys(buildArgs) {
		args = append(args, "--build-arg", k+"="+buildArgs[k])
	}
	for _, k := range sortedKeys(labels) {
		args = append(args, "--label", k+"="+labels[k])
	}
	cmd := exec.CommandContext(ctx, c.Exe, append(args, dir)...)
	cmd.Stdout = out
	cmd.Stderr = out
	return cmd.Run()
}

// ImageLabel returns the value of one label of the image ref, or "" if the
// image has no such label.
func (c *CLI) ImageLabel(ctx context.Context, ref, key string) (string, error) {
	out, err := c.run(ctx, "image", "inspect", "--format", "{{json .Labels}}", ref)
	if err != nil {
		return "", err
	}
	var labels map[string]string
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &labels); err != nil {
		return "", fmt.Errorf("podman image inspect: %w", err)
	}
	return labels[key], nil
}

// Tag gives the image src the name dst too.
func (c *CLI) Tag(ctx context.Context, src, dst string) error {
	_, err := c.run(ctx, "tag", src, dst)
	return err
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
