package podman

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Mount is one bind mount or named volume.
type Mount struct {
	Volume   bool   // Source is a volume name, not a host path
	Source   string // host path or volume name
	Dest     string // path in the container
	ReadOnly bool
	// Propagation is the bind propagation, as rslave; the default if empty.
	Propagation string
}

// Tmpfs is one tmpfs mount.
type Tmpfs struct {
	Dest    string
	Options string
}

// Spec is a repo container. Argv always adds --network=none, --cap-drop=ALL,
// no-new-privileges, and the user namespace. Only Nested relaxes the
// hardening, and only for a test container (ADR-026).
type Spec struct {
	Name       string
	Hostname   string
	Image      string
	Entrypoint string
	Command    []string
	Workdir    string
	// Env holds KEY=VALUE pairs. podman puts them on its command line,
	// which every process of the host user can read, so a secret must never
	// go here. Secrets go into the environment of a session instead.
	Env       []string
	Mounts    []Mount
	Tmpfs     []Tmpfs
	Labels    map[string]string
	PidsLimit int
	Memory    string // for example "8g"; empty for no limit
	CPUs      string // for example "4"; empty for no limit
	// Nested gives the capabilities and /dev/fuse that rootless podman in
	// the container needs (ADR-026). The capabilities hold only in the
	// user namespace of the container, and no-new-privileges stays.
	Nested bool
}

// NestedCaps are the capabilities of a container with Nested: the default
// set of podman without NET_BIND_SERVICE, measured as the smallest set with
// which podman in the container runs a nested container.
var NestedCaps = []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "KILL", "SETFCAP", "SETGID", "SETPCAP", "SETUID", "SYS_CHROOT"}

// UserNS maps the host user onto uid and gid 1000, the user of the image.
const UserNS = "keep-id:uid=1000,gid=1000"

// Argv renders the "podman run" arguments, without the executable name.
func (s Spec) Argv() ([]string, error) {
	if s.Name == "" || s.Image == "" {
		return nil, errors.New("spec: name and image are necessary")
	}
	argv := []string{
		"run", "--detach",
		"--name", s.Name,
		"--network=none",
		"--cap-drop=ALL",
		"--security-opt=no-new-privileges",
		// The mounts come from the home directory, with home labels. With
		// the label of a container, SELinux refuses to run the guest
		// binary and to read the repo (ADR-021).
		"--security-opt=label=disable",
		"--userns=" + UserNS,
	}
	if s.Nested {
		argv = append(argv, "--cap-add="+strings.Join(NestedCaps, ","), "--device=/dev/fuse")
	}
	if s.Hostname != "" {
		argv = append(argv, "--hostname", s.Hostname)
	}
	if s.PidsLimit > 0 {
		argv = append(argv, "--pids-limit="+strconv.Itoa(s.PidsLimit))
	}
	if s.Memory != "" {
		// The same value for swap: the limit then holds for memory and swap
		// together.
		argv = append(argv, "--memory="+s.Memory, "--memory-swap="+s.Memory)
	}
	if s.CPUs != "" {
		argv = append(argv, "--cpus="+s.CPUs)
	}
	if s.Workdir != "" {
		argv = append(argv, "--workdir="+s.Workdir)
	}
	for _, m := range s.Mounts {
		// --mount splits its value at commas, so a comma in a path would
		// add a mount option.
		for _, v := range []string{m.Source, m.Dest} {
			if v == "" || strings.ContainsAny(v, ",\n") {
				return nil, fmt.Errorf("spec: mount path %q is empty or has a comma or a newline", v)
			}
		}
		typ := "bind"
		if m.Volume {
			typ = "volume"
		}
		opt := fmt.Sprintf("type=%s,src=%s,dst=%s", typ, m.Source, m.Dest)
		if m.ReadOnly {
			opt += ",ro"
		}
		if m.Propagation != "" {
			opt += ",bind-propagation=" + m.Propagation
		}
		argv = append(argv, "--mount", opt)
	}
	for _, t := range s.Tmpfs {
		argv = append(argv, "--tmpfs", t.Dest+":"+t.Options)
	}
	keys := make([]string, 0, len(s.Labels))
	for k := range s.Labels {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if strings.ContainsAny(k+s.Labels[k], "\n") {
			return nil, fmt.Errorf("spec: label %q has a newline", k)
		}
		argv = append(argv, "--label", k+"="+s.Labels[k])
	}
	for _, e := range s.Env {
		if !strings.Contains(e, "=") || strings.Contains(e, "\n") {
			return nil, fmt.Errorf("spec: environment entry %q is not KEY=VALUE", e)
		}
		argv = append(argv, "--env", e)
	}
	if s.Entrypoint != "" {
		argv = append(argv, "--entrypoint", s.Entrypoint)
	}
	argv = append(argv, s.Image)
	return append(argv, s.Command...), nil
}
