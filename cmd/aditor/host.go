package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/scuq/aditor/assets"
	"github.com/scuq/aditor/internal/daemon"
	"github.com/scuq/aditor/internal/paths"
	"github.com/scuq/aditor/internal/podman"
)

// unit is the systemd user unit. KillMode=process: a stop of the unit kills
// only the daemon. The containers run in scopes of their own and stay.
const unit = `[Unit]
Description=aditor daemon

[Service]
Type=notify
ExecStart=%q daemon
KillMode=process
Restart=on-failure
RestartSec=2

[Install]
WantedBy=default.target
`

func cmdInstall(args []string) int {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	now := fs.Bool("now", false, "enable and start the unit")
	if fs.Parse(args) != nil {
		return 2
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return fail("cannot find the aditor binary: %v", err)
	}
	if strings.ContainsAny(exe, "\"\\\n%") {
		return fail("the path %q has a character that a systemd unit cannot hold", exe)
	}
	cfg := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(cfg) {
		home, _ := os.UserHomeDir()
		cfg = filepath.Join(home, ".config")
	}
	path := filepath.Join(cfg, "systemd", "user", "aditor.service")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fail("%v", err)
	}
	if err := os.WriteFile(path, []byte(fmt.Sprintf(unit, exe)), 0o644); err != nil {
		return fail("%v", err)
	}
	fmt.Printf("wrote %s\n", path)
	steps := [][]string{{"systemctl", "--user", "daemon-reload"}}
	if *now {
		steps = append(steps, []string{"systemctl", "--user", "enable", "--now", "aditor.service"})
	}
	for _, s := range steps {
		cmd := exec.Command(s[0], s[1:]...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fail("%s: %v", strings.Join(s, " "), err)
		}
	}
	if !*now {
		fmt.Println("start it with: systemctl --user enable --now aditor.service")
	}
	return 0
}

func cmdImage(args []string) int {
	if len(args) == 0 || args[0] != "build" {
		fmt.Fprintln(os.Stderr, "usage: aditor image build [--no-cache] [--tag REF]")
		return 2
	}
	fs := flag.NewFlagSet("image build", flag.ContinueOnError)
	noCache := fs.Bool("no-cache", false, "build all layers again")
	tag := fs.String("tag", daemon.DefaultImage, "the image reference")
	if fs.Parse(args[1:]) != nil {
		return 2
	}
	dir, err := os.MkdirTemp("", "aditor-image-")
	if err != nil {
		return fail("%v", err)
	}
	defer os.RemoveAll(dir)
	if err := assets.WriteContext(dir); err != nil {
		return fail("%v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	labels := map[string]string{podman.LabelRecipe: assets.RecipeHash()}
	if err := podman.NewCLI().Build(ctx, dir, *tag, labels, *noCache, os.Stdout); err != nil {
		return fail("image build: %v", err)
	}
	fmt.Printf("built %s (recipe %s)\n", *tag, assets.RecipeHash())
	return 0
}

func cmdDoctor() int {
	failed := false
	report := func(ok bool, warnOnly bool, name, detail string) {
		level := "ok  "
		switch {
		case !ok && warnOnly:
			level = "warn"
		case !ok:
			level = "FAIL"
			failed = true
		}
		fmt.Printf("%s  %-14s %s\n", level, name, detail)
	}
	_, err := exec.LookPath("podman")
	report(err == nil, false, "podman", "the podman command is on PATH")
	_, err = exec.LookPath("systemd-run")
	report(err == nil, false, "systemd-run", "starts each container in a scope of its own")
	report(os.Geteuid() != 0, false, "rootless", "aditor runs as a normal user, not as root")
	_, err = os.Stat("/sys/fs/cgroup/cgroup.controllers")
	report(err == nil, false, "cgroups v2", "/sys/fs/cgroup/cgroup.controllers exists")
	p, err := paths.Resolve()
	report(err == nil, false, "runtime dir", "XDG_RUNTIME_DIR is set")

	out, _ := exec.Command("loginctl", "show-user", fmt.Sprint(os.Getuid()), "-p", "Linger", "--value").Output()
	report(strings.TrimSpace(string(out)) == "yes", true, "linger",
		"containers keep running after logout (fix: loginctl enable-linger)")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ok, _ := podman.NewCLI().ImageExists(ctx, daemon.DefaultImage)
	report(ok, true, "image", daemon.DefaultImage+" exists (fix: aditor image build)")

	if err == nil {
		c, derr := net.DialTimeout("unix", p.DaemonSocket(), time.Second)
		if derr == nil {
			_ = c.Close()
		}
		report(derr == nil, true, "daemon", "the daemon answers on "+p.DaemonSocket())
	}
	if err == nil {
		_, cerr := os.Stat(p.TLS() + "/ca.pem")
		report(cerr == nil, true, "tls ca", p.TLS()+"/ca.pem exists: trust it in the browser one time (the daemon makes it at its first start)")
	}
	_, perr := os.Stat("/etc/pam.d/aditor")
	report(perr == nil, true, "pam", "/etc/pam.d/aditor exists (without it, the password login uses /etc/pam.d/other)")
	if failed {
		return 1
	}
	return 0
}
