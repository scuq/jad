package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/scuq/jad/internal/daemon"
	"github.com/scuq/jad/internal/paths"
	"github.com/scuq/jad/internal/tlsca"
)

// The daemon on macOS is the LaunchAgent agentLabel (ADR-015).
const agentLabel = "io.jad.daemon"

// caName is the common name of the local CA, as the keychain shows it.
const caName = "jad local CA"

func agentTarget() string { return "gui/" + strconv.Itoa(os.Getuid()) + "/" + agentLabel }

func agentPath(home string) string {
	return filepath.Join(home, "Library", "LaunchAgents", agentLabel+".plist")
}

func loginKeychain(home string) string {
	return filepath.Join(home, "Library", "Keychains", "login.keychain-db")
}

// installDarwin writes the LaunchAgent of the daemon, trusts the local CA
// in the login keychain, with app writes jad.app, and with now (re)starts
// the daemon. macOS has no containers (ADR-015): there is no image and no
// linger.
func installDarwin(exe string, now, trust, app bool) int {
	home, err := os.UserHomeDir()
	if err != nil {
		return fail("%v", err)
	}
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	logDir := filepath.Join(home, "Library", "Logs", "jad")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return fail("%v", err)
	}
	plist := daemon.LaunchdPlist(agentLabel, []string{exe, "daemon"}, nil, home,
		filepath.Join(logDir, "daemon.log"), true)
	path := agentPath(home)
	if err := writeFile(path, plist); err != nil {
		return fail("%v", err)
	}
	if app {
		if err := installMacApp(home, exe); err != nil {
			return fail("%v", err)
		}
	}
	trusted := false
	if trust {
		// The daemon makes the CA at its first start too. Install makes
		// it here, so that the browser trusts it before the start.
		ca, err := tlsca.Load(p.TLS())
		if err != nil {
			return fail("local CA: %v", err)
		}
		trusted = trustKeychain(home, ca.CertPath())
	}
	if now {
		// bootout first: a loaded agent keeps the old binary.
		_ = exec.Command("launchctl", "bootout", agentTarget()).Run()
		_ = exec.Command("launchctl", "enable", agentTarget()).Run()
		if err := runCmd("launchctl", "bootstrap", "gui/"+strconv.Itoa(os.Getuid()), path); err != nil {
			return fail("%v", err)
		}
		waitSocket(p.DaemonSocket(), 10*time.Second)
	} else {
		fmt.Printf("start it with: launchctl bootstrap gui/%d %s\n", os.Getuid(), path)
	}
	fmt.Println()
	code := doctorDarwin()
	fmt.Println("\nmacOS runs host repos only: add a repo with jad add --host DIR")
	if trusted {
		fmt.Println("next: restart the browser if it runs, then run: jad open")
	} else {
		fmt.Printf("next: trust %s in Keychain Access, then run: jad open\n", p.TLS()+"/ca.pem")
	}
	return code
}

// waitSocket waits until the daemon answers on sock, or until the timeout.
func waitSocket(sock string, timeout time.Duration) {
	for end := time.Now().Add(timeout); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if c, err := net.DialTimeout("unix", sock, time.Second); err == nil {
			_ = c.Close()
			return
		}
	}
}

// trustKeychain puts the CA in certPath into the login keychain, trusted
// as a root for TLS. Safari, Chrome, Edge and Brave read this trust. An old
// CA of the same name goes first. macOS asks for the password of the user.
// A failure gives a warning, not an error.
func trustKeychain(home, certPath string) bool {
	kc := loginKeychain(home)
	for i := 0; i < 8; i++ {
		if exec.Command("security", "delete-certificate", "-c", caName, kc).Run() != nil {
			break
		}
	}
	fmt.Println("macOS asks for your password to trust the local CA of jad")
	out, err := exec.Command("security", "add-trusted-cert", "-r", "trustRoot", "-p", "ssl", "-k", kc, certPath).CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warn: trust the local CA in the keychain: %v: %s\n", err, bytes.TrimSpace(out))
		fmt.Fprintf(os.Stderr, "  run: security add-trusted-cert -r trustRoot -p ssl -k %s %s\n", kc, certPath)
		return false
	}
	fmt.Printf("trusted the local CA in %s\n", kc)
	return true
}

// keychainTrusted says whether macOS trusts the CA in certPath for TLS.
func keychainTrusted(certPath string) bool {
	return exec.Command("security", "verify-cert", "-c", certPath, "-p", "ssl", "-L").Run() == nil
}

// doctorDarwin checks a macOS host.
func doctorDarwin() int {
	failed := false
	report := func(ok, warnOnly bool, name, detail string) {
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
	report(true, true, "runtime", "macOS: host repos only, no containers (ADR-015)")
	report(os.Geteuid() != 0, false, "user", "jad runs as a normal user, not as root")
	_, err := exec.LookPath("launchctl")
	report(err == nil, false, "launchctl", "starts the daemon and the host repos")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	agentErr := exec.CommandContext(ctx, "launchctl", "print", agentTarget()).Run()
	report(agentErr == nil, true, "launch agent", agentLabel+" is loaded (fix: jad install --now)")
	p, err := paths.Resolve()
	report(err == nil, false, "runtime dir", "the directory of the sockets")
	if err != nil {
		return 1
	}
	c, derr := net.DialTimeout("unix", p.DaemonSocket(), time.Second)
	if derr == nil {
		_ = c.Close()
	}
	report(derr == nil, true, "daemon", "the daemon answers on "+p.DaemonSocket())
	ca := p.TLS() + "/ca.pem"
	_, cerr := os.Stat(ca)
	report(cerr == nil, true, "tls ca", ca+" exists (the daemon makes it at its first start)")
	if cerr == nil {
		report(keychainTrusted(ca), true, "tls trust", "macOS trusts the local CA (fix: jad install)")
	}
	if failed {
		return 1
	}
	return 0
}

// macBrowsers are Chromium-based browsers of macOS, in the order open
// tries them, below /Applications or ~/Applications.
var macBrowsers = []string{
	"Google Chrome.app/Contents/MacOS/Google Chrome",
	"Chromium.app/Contents/MacOS/Chromium",
	"Brave Browser.app/Contents/MacOS/Brave Browser",
	"Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
	"Vivaldi.app/Contents/MacOS/Vivaldi",
}

// macBrowser returns the first browser of macBrowsers, or "".
func macBrowser(home string) string {
	for _, b := range macBrowsers {
		for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
			if st, err := os.Stat(filepath.Join(dir, b)); err == nil && st.Mode().IsRegular() {
				return filepath.Join(dir, b)
			}
		}
	}
	return ""
}
