package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/scuq/jad/internal/fsutil"
	"github.com/scuq/jad/internal/paths"
)

// appBrowsers are Chromium-based browsers, in the order open tries them.
// Each one shows a page given with --app in a window of its own, with no
// tabs and no address bar. Firefox has no such mode on Linux.
var appBrowsers = []string{
	"chromium", "chromium-browser", "google-chrome", "google-chrome-stable",
	"brave-browser", "brave", "microsoft-edge", "vivaldi",
}

// cmdOpen gets a one-time login ticket from the daemon and opens the web
// interface with it.
func cmdOpen(args []string) int {
	fs := flag.NewFlagSet("open", flag.ContinueOnError)
	printOnly := fs.Bool("print", false, "print the link and start no browser")
	tab := fs.Bool("tab", false, "open a tab of the default browser, not an app window")
	browser := fs.String("browser", "", "the Chromium-based browser for the app window")
	asJSON := fs.Bool("json", false, "print the link and the local CA as JSON, for the desktop app")
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	graphical := os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("DISPLAY") != ""
	if runtime.GOOS == "darwin" || paths.IsWSL() {
		// A login over SSH has no screen to show the browser on. WSL shows
		// the Windows browser, also without WSLg.
		graphical = os.Getenv("SSH_CONNECTION") == ""
	}
	// The desktop app gets its own link through --json (ADR-018).
	if !*asJSON && !*printOnly && !*tab && *browser == "" && graphical && !paths.IsWSL() {
		home, _ := os.UserHomeDir()
		if argv := desktopCommand(home); argv != nil {
			if err := startDetached(argv); err != nil {
				return fail("start the jad app: %v", err)
			}
			fmt.Println("opened the workbench in the jad app")
			return 0
		}
	}
	var out struct {
		URL string `json:"url"`
		// In the gateway mode, the CA of the gateway, or empty for a
		// certificate of the administrator.
		CA      string `json:"ca"`
		Gateway bool   `json:"gateway"`
	}
	if err := newClient(p.DaemonSocket()).do("POST", "/v1/login-ticket", nil, &out); err != nil {
		return fail("%v", err)
	}
	if *asJSON {
		ca := []byte(out.CA)
		if !out.Gateway {
			if ca, err = os.ReadFile(filepath.Join(p.TLS(), "ca.pem")); err != nil {
				return fail("local CA: %v", err)
			}
		}
		_ = json.NewEncoder(os.Stdout).Encode(map[string]string{"url": out.URL, "ca": string(ca)})
		return 0
	}
	if out.Gateway && out.CA != "" {
		fmt.Fprintln(os.Stderr, "the gateway uses its own CA: a browser must trust /var/lib/jad-gateway/ca.pem")
	}
	var argv []string
	if !*printOnly && graphical {
		if argv, err = browserCommand(*browser, *tab, p.OpenPage()); err != nil {
			return fail("%v", err)
		}
	}
	if argv == nil {
		fmt.Println(out.URL)
		fmt.Fprintln(os.Stderr, "The link logs in one time, within 60 seconds.")
		return 0
	}
	// Each local user can read the argv of each process. So the ticket goes
	// into a page in the runtime directory, and the browser gets its path.
	page := `<!doctype html><meta charset="utf-8"><meta name="referrer" content="no-referrer">` +
		`<meta http-equiv="refresh" content="0;url=` + html.EscapeString(out.URL) + `"><title>jad</title>`
	if err := fsutil.WriteAtomic(p.OpenPage(), []byte(page), 0o600); err != nil {
		return fail("%v", err)
	}
	if err := startDetached(argv); err != nil {
		return fail("start the browser: %v", err)
	}
	fmt.Printf("opened the workbench with %s\n", filepath.Base(argv[0]))
	return 0
}

// startDetached starts argv in a session of its own, so the window stays
// when the terminal closes.
func startDetached(argv []string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// browserCommand returns the command that opens page. A named browser or
// the first browser of appBrowsers opens an app window, unless tab is set.
// Else xdg-open, or open(1) on macOS, opens the page in the default browser.
// On WSL, the default browser of Windows opens the page. With no browser,
// browserCommand returns nil, and open prints the link.
func browserCommand(name string, tab bool, page string) ([]string, error) {
	app := func(path string) []string {
		u := (&url.URL{Scheme: "file", Path: page}).String()
		return []string{path, "--app=" + u, "--class=jad"}
	}
	if name != "" {
		path, err := exec.LookPath(name)
		if err != nil {
			return nil, fmt.Errorf("browser %q: %w", name, err)
		}
		return app(path), nil
	}
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		if b := macBrowser(home); b != "" && !tab {
			return app(b), nil
		}
		// open(1) opens the page in the default browser.
		return []string{"/usr/bin/open", page}, nil
	}
	if paths.IsWSL() {
		return wslBrowser(page, wslWinPath), nil
	}
	if !tab {
		for _, b := range appBrowsers {
			if path, err := exec.LookPath(b); err == nil {
				return app(path), nil
			}
		}
	}
	if path, err := exec.LookPath("xdg-open"); err == nil {
		return []string{path, page}, nil
	}
	return nil, nil
}

// wslBrowser returns the command that opens page in the default browser of
// Windows, or nil. wslview of wslu converts the path itself. explorer.exe
// gets the Windows path of the page, which toWin gives. The Windows
// browser reads the page through \\wsl.localhost, so the ticket stays out
// of the argv, as on Linux.
func wslBrowser(page string, toWin func(string) (string, error)) []string {
	if path, err := exec.LookPath("wslview"); err == nil {
		return []string{path, page}
	}
	explorer, err := exec.LookPath("explorer.exe")
	if err != nil {
		return nil
	}
	win, err := toWin(page)
	if err != nil {
		return nil
	}
	return []string{explorer, win}
}

// wslWinPath converts a Linux path to a Windows path with wslpath.
func wslWinPath(p string) (string, error) {
	out, err := exec.Command("wslpath", "-w", p).Output()
	if err != nil {
		return "", fmt.Errorf("wslpath: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
