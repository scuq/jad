package main

import (
	"flag"
	"fmt"
	"html"
	"os"
	"os/exec"

	"github.com/scuq/aditor/internal/fsutil"
	"github.com/scuq/aditor/internal/paths"
)

// cmdOpen gets a one-time login ticket from the daemon and opens the web
// interface with it.
func cmdOpen(args []string) int {
	fs := flag.NewFlagSet("open", flag.ContinueOnError)
	printOnly := fs.Bool("print", false, "print the link and start no browser")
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
	browser, lerr := exec.LookPath("xdg-open")
	graphical := os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("DISPLAY") != ""
	if *printOnly || lerr != nil || !graphical {
		fmt.Println(out.URL)
		fmt.Fprintln(os.Stderr, "The link logs in one time, within 60 seconds.")
		return 0
	}
	// Each local user can read the argv of each process. So the ticket goes
	// into a page in the runtime directory, and the browser gets its path.
	page := `<!doctype html><meta charset="utf-8"><meta name="referrer" content="no-referrer">` +
		`<meta http-equiv="refresh" content="0;url=` + html.EscapeString(out.URL) + `"><title>aditor</title>`
	if err := fsutil.WriteAtomic(p.OpenPage(), []byte(page), 0o600); err != nil {
		return fail("%v", err)
	}
	cmd := exec.Command(browser, p.OpenPage())
	if err := cmd.Start(); err != nil {
		return fail("start the browser: %v", err)
	}
	_ = cmd.Process.Release()
	fmt.Println("opened the workbench in the browser")
	return 0
}
