package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/scuq/jad/internal/daemon"
	"github.com/scuq/jad/internal/paths"
	"github.com/scuq/jad/internal/tlsca"
	"github.com/scuq/jad/internal/web"
)

// unit is the systemd user unit. KillMode=process: a stop of the unit kills
// only the daemon. The containers run in scopes of their own and stay.
const unit = `[Unit]
Description=jad daemon

[Service]
Type=notify
ExecStart=%q daemon
KillMode=process
Restart=on-failure
RestartSec=2

[Install]
WantedBy=default.target
`

// desktopEntry puts `jad open` into the application menu. The class
// matches the --class that open gives a Chromium-based browser, so the
// dock shows the app window under this entry.
const desktopEntry = `[Desktop Entry]
Type=Application
Name=jad
GenericName=Agent workbench
Comment=Open the jad workbench in its own window
Exec="%s" open
Icon=jad
Terminal=false
Categories=Development;
StartupNotify=true
StartupWMClass=jad
`

func cmdInstall(args []string) int {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	now := flags.Bool("now", false, "enable and start the unit")
	desktop := flags.Bool("desktop", true, "also write the menu entry and the icon")
	linger := flags.Bool("linger", true, "let the user services run without a login")
	trust := flags.Bool("trust", true, "put the local CA into the browser trust stores of this user")
	imageFlag := flags.String("image", "auto", "build the image: auto (when missing or of an older recipe), always, never")
	if flags.Parse(args) != nil {
		return 2
	}
	mode, err := parseImageMode(*imageFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return fail("cannot find the jad binary: %v", err)
	}
	if strings.ContainsAny(exe, "\"\\\n%`$") {
		return fail("the path %q has a character that a systemd unit or a menu entry cannot hold", exe)
	}
	if runtime.GOOS == "darwin" {
		return installDarwin(exe, *now, *trust, *desktop)
	}
	cfg := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(cfg) {
		home, _ := os.UserHomeDir()
		cfg = filepath.Join(home, ".config")
	}
	removeLegacy(cfg)
	path := filepath.Join(cfg, "systemd", "user", "jad.service")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fail("%v", err)
	}
	if err := os.WriteFile(path, []byte(fmt.Sprintf(unit, exe)), 0o644); err != nil {
		return fail("%v", err)
	}
	fmt.Printf("wrote %s\n", path)
	if *desktop {
		if err := installDesktop(exe); err != nil {
			return fail("%v", err)
		}
	}
	// The daemon makes the CA at its first start too. Install makes it
	// here, so that the browser trusts it before the start.
	trusted := 0
	if *trust {
		p, err := paths.Resolve()
		if err != nil {
			return fail("%v", err)
		}
		// The directories of aditor move first, or a new CA blocks the
		// move of the old one. removeLegacy stopped the aditor service.
		if _, err := paths.MigrateLegacy(p); err != nil {
			return fail("move the directories of aditor: %v", err)
		}
		ca, err := tlsca.Load(p.TLS())
		if err != nil {
			return fail("local CA: %v", err)
		}
		trusted = trustCA(ca.CertPath())
		if paths.IsWSL() {
			trusted += trustWindowsCA(ca.CertPath())
		}
	}
	if err := runCmd("systemctl", "--user", "daemon-reload"); err != nil {
		return fail("%v", err)
	}
	if *linger && !lingerOn() {
		// polkit lets a user turn on linger for themselves on most hosts.
		if err := runCmd("loginctl", "enable-linger"); err != nil {
			fmt.Fprintf(os.Stderr, "warn: %v: run it yourself, or containers stop at logout\n", err)
		}
	}
	if mode != imageNever {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		exists, current, err := imageState(ctx, daemon.DefaultImage)
		if err == nil && mode.needBuild(exists, current) {
			err = buildImage(ctx, false, daemon.DefaultImage)
		}
		stop()
		if err != nil {
			return fail("image: %v", err)
		}
	}
	if *now {
		// restart also starts a stopped unit, and makes a running daemon
		// use the new binary after an upgrade.
		for _, s := range [][]string{
			{"systemctl", "--user", "enable", "jad.service"},
			{"systemctl", "--user", "restart", "jad.service"},
		} {
			if err := runCmd(s[0], s[1:]...); err != nil {
				return fail("%v", err)
			}
		}
	} else {
		fmt.Println("start it with: systemctl --user enable --now jad.service")
	}
	fmt.Println()
	code := cmdDoctor()
	if p, err := paths.Resolve(); err == nil {
		if trusted > 0 {
			fmt.Println("\nnext: restart the browser if it runs, then run: jad open")
		} else {
			fmt.Printf("\nnext: trust %s in the browser, then run: jad open\n", p.TLS()+"/ca.pem")
		}
	}
	return code
}

// runCmd runs a command with the output on the terminal.
func runCmd(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

// lingerOn says whether the user services of this user run without a login.
func lingerOn() bool {
	out, _ := exec.Command("loginctl", "show-user", fmt.Sprint(os.Getuid()), "-p", "Linger", "--value").Output()
	return strings.TrimSpace(string(out)) == "yes"
}

// installDesktop writes the menu entry and the logo as the icon "jad".
func installDesktop(exe string) error {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, _ := os.UserHomeDir()
		data = filepath.Join(home, ".local", "share")
	}
	icon, err := fs.ReadFile(web.FS(), "favicon.svg")
	if err != nil {
		fmt.Fprintln(os.Stderr, "this build has no client files, so no icon: run make build")
	} else {
		path := filepath.Join(data, "icons", "hicolor", "scalable", "apps", "jad.svg")
		if err := writeFile(path, icon); err != nil {
			return err
		}
	}
	path := filepath.Join(data, "applications", "jad.desktop")
	return writeFile(path, []byte(fmt.Sprintf(desktopEntry, exe)))
}

// removeLegacy stops the user service of aditor, the name of jad before
// ADR-012, and removes its unit, menu entry and icon. A file that does
// not exist is no error.
func removeLegacy(cfg string) {
	unitPath := filepath.Join(cfg, "systemd", "user", paths.LegacyName+".service")
	if _, err := os.Stat(unitPath); err == nil {
		if err := runCmd("systemctl", "--user", "disable", "--now", paths.LegacyName+".service"); err != nil {
			fmt.Fprintf(os.Stderr, "warn: %v\n", err)
		}
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, _ := os.UserHomeDir()
		data = filepath.Join(home, ".local", "share")
	}
	for _, f := range []string{
		unitPath,
		filepath.Join(data, "applications", paths.LegacyName+".desktop"),
		filepath.Join(data, "icons", "hicolor", "scalable", "apps", paths.LegacyName+".svg"),
	} {
		if err := os.Remove(f); err == nil {
			fmt.Printf("removed %s\n", f)
		} else if !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "warn: %v\n", err)
		}
	}
}

func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", path)
	return nil
}

func cmdDoctor() int {
	if runtime.GOOS == "darwin" {
		return doctorDarwin()
	}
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
	report(os.Geteuid() != 0, false, "rootless", "jad runs as a normal user, not as root")
	_, err = os.Stat("/sys/fs/cgroup/cgroup.controllers")
	report(err == nil, false, "cgroups v2", "/sys/fs/cgroup/cgroup.controllers exists")
	p, err := paths.Resolve()
	report(err == nil, false, "runtime dir", "XDG_RUNTIME_DIR is set")

	wsl := paths.IsWSL()
	if wsl {
		_, serr := os.Stat("/run/systemd/system")
		report(serr == nil, false, "wsl systemd",
			"systemd runs in WSL (fix: [boot] systemd=true in /etc/wsl.conf, then wsl.exe --shutdown in Windows)")
	}
	report(lingerOn(), true, "linger",
		"containers keep running after logout (fix: loginctl enable-linger)")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	exists, current, _ := imageState(ctx, daemon.DefaultImage)
	report(exists, true, "image", daemon.DefaultImage+" exists (fix: jad image build)")
	if exists {
		report(current, true, "image current", "the image has the recipe of this binary and the overlay on disk (fix: jad image build)")
	}
	if h, err := overlayHash(overlayDir()); err == nil && h != "" {
		report(true, true, "image overlay", overlayDir()+"/Containerfile builds on the base")
	}

	if err == nil {
		c, derr := net.DialTimeout("unix", p.DaemonSocket(), time.Second)
		if derr == nil {
			_ = c.Close()
		}
		report(derr == nil, true, "daemon", "the daemon answers on "+p.DaemonSocket())
		var rep daemon.JanitorReport
		if derr == nil && newClient(p.DaemonSocket()).do("GET", "/v1/janitor", nil, &rep) == nil {
			report(rep.Reclaim < janitorWarn, true, "janitor",
				"a safe clean frees "+humanBytes(rep.Reclaim)+" (fix: jad janitor, then jad janitor clean --safe)")
		}
	}
	if err == nil {
		ca := p.TLS() + "/ca.pem"
		_, cerr := os.Stat(ca)
		report(cerr == nil, true, "tls ca", ca+" exists (the daemon makes it at its first start)")
		if cerr == nil {
			home, _ := os.UserHomeDir()
			report(caTrusted(chromiumDB(home), ca), true, "tls trust",
				"Chromium trusts the local CA (fix: jad install, with certutil on PATH)")
			if wsl {
				report(windowsCATrusted(ca), true, "tls windows",
					"the Windows root store of the user trusts the local CA (fix: jad install)")
			}
		}
	}
	_, perr := os.Stat("/etc/pam.d/jad")
	if _, lerr := os.Stat("/etc/pam.d/" + paths.LegacyName); perr != nil && lerr == nil {
		report(false, true, "pam", "/etc/pam.d/jad exists (the daemon uses /etc/pam.d/"+paths.LegacyName+" now: rename it to jad)")
	} else {
		report(perr == nil, true, "pam", "/etc/pam.d/jad exists (without it, the password login uses /etc/pam.d/other)")
	}
	if failed {
		return 1
	}
	return 0
}
