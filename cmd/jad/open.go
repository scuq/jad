package main

import (
	"flag"
	"fmt"
	"html"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	var out struct {
		URL string `json:"url"`
	}
	if err := newClient(p.DaemonSocket()).do("POST", "/v1/login-ticket", nil, &out); err != nil {
		return fail("%v", err)
	}
	graphical := os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("DISPLAY") != ""
	if runtime.GOOS == "darwin" {
		// A login over SSH has no screen to show the browser on.
		graphical = os.Getenv("SSH_CONNECTION") == ""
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
	cmd := exec.Command(argv[0], argv[1:]...)
	// A session of its own: the browser stays when the terminal closes.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fail("start the browser: %v", err)
	}
	_ = cmd.Process.Release()
	fmt.Printf("opened the workbench with %s\n", filepath.Base(argv[0]))
	return 0
}

// browserCommand returns the command that opens page. A named browser or
// the first browser of appBrowsers opens an app window, unless tab is set.
// Else xdg-open, or open(1) on macOS, opens the page in the default browser. With no browser,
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
