package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/scuq/jad/internal/daemon"
	"github.com/scuq/jad/internal/paths"
	"github.com/scuq/jad/internal/proto"
	"github.com/scuq/jad/internal/registry"
)

// client talks to the control socket of the daemon.
type client struct {
	http.Client
	sock string
}

func newClient(sock string) *client {
	c := &client{sock: sock}
	c.Timeout = 3 * time.Minute
	c.Transport = &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		},
	}
	return c
}

func (c *client) do(method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://jad"+path, body)
	if err != nil {
		return err
	}
	resp, err := c.Do(req)
	if err != nil {
		var op *net.OpError
		if errors.As(err, &op) {
			return fmt.Errorf("no daemon answers on %s: start it with %s", c.sock, startHint)
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return errors.New(e.Error)
	}
	if out != nil && resp.StatusCode != http.StatusNoContent {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// repoID accepts a repo ID or the directory of a repo.
// repoID turns a directory or a repo name into a repo ID. An ID, a name
// of two repos, or an unknown name stays as it is, and the daemon answers.
func repoID(arg string) string {
	if st, err := os.Stat(arg); err == nil && st.IsDir() {
		if id, _, err := registry.Identity(arg); err == nil {
			return id
		}
	}
	p, err := paths.Resolve()
	if err != nil {
		return arg
	}
	var list []daemon.RepoStatus
	if newClient(p.DaemonSocket()).do("GET", "/v1/repos", nil, &list) != nil {
		return arg
	}
	id, n := arg, 0
	for _, r := range list {
		if r.ID == arg {
			return arg
		}
		if r.Name == arg {
			id = r.ID
			n++
		}
	}
	if n == 1 {
		return id
	}
	return arg
}

func cmdClient(cmd string, args []string) int {
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	c := newClient(p.DaemonSocket())
	need := func(n int, form string) bool {
		if len(args) < n {
			fmt.Fprintf(os.Stderr, "usage: jad %s\n", form)
			return false
		}
		return true
	}

	switch cmd {
	case "status":
		var st daemon.DaemonStatus
		if err := c.do("GET", "/v1/status", nil, &st); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("daemon %s, guest %s, protocol %d\nrepos %d, running %d\n",
			st.Version, st.Guest, st.Proto, st.Repos, st.Running)

	case "ls":
		var list []daemon.RepoStatus
		if err := c.do("GET", "/v1/repos", nil, &list); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tNAME\tRUNTIME\tSTATE\tGUEST\tGIT\tPATH")
		for _, r := range list {
			guest := "-"
			if r.Guest.Connected {
				guest = "connected"
			} else if r.State == "running" {
				guest = "not connected"
			}
			runtime, git := "container", string(r.GitMode)
			if r.Host {
				runtime, git = "host", "-" // no git mode mounts on the host (ADR-014)
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.ID, r.Name, runtime, r.State, guest, git, r.Path)
		}
		_ = w.Flush()

	case "add":
		fs := flag.NewFlagSet("add", flag.ContinueOnError)
		host := fs.Bool("host", false, "run the repo on the host, without a container and its sandbox (ADR-014)")
		if fs.Parse(args) != nil {
			return 2
		}
		args = fs.Args()
		if !need(1, "add [--host] DIR") {
			return 2
		}
		abs, err := filepath.Abs(args[0])
		if err != nil {
			return fail("%v", err)
		}
		var r registry.Repo
		if err := c.do("POST", "/v1/repos", map[string]any{"path": abs, "host": *host}, &r); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("%s %s\n", r.ID, r.Path)
		if r.Host {
			fmt.Fprintln(os.Stderr, "warn: a host repo has no sandbox: its processes run as you, with your files and network")
		}

	case "rm":
		fs := flag.NewFlagSet("rm", flag.ContinueOnError)
		volumes := fs.Bool("volumes", false, "also remove the home volume and the scratch directory")
		if fs.Parse(args) != nil {
			return 2
		}
		args = fs.Args()
		if !need(1, "rm [--volumes] REPO") {
			return 2
		}
		q := ""
		if *volumes {
			q = "?volumes=true"
		}
		if err := c.do("DELETE", "/v1/repos/"+repoID(args[0])+q, nil, nil); err != nil {
			return fail("%v", err)
		}

	case "start", "stop":
		if !need(1, cmd+" REPO") {
			return 2
		}
		var st daemon.RepoStatus
		if err := c.do("POST", "/v1/repos/"+repoID(args[0])+"/"+cmd, nil, &st); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("%s %s %s\n", st.ID, st.Name, st.State)

	case "sessions":
		if !need(1, "sessions REPO") {
			return 2
		}
		var list []proto.SessionInfo
		if err := c.do("GET", "/v1/repos/"+repoID(args[0])+"/sessions", nil, &list); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tKIND\tSTATE\tSTARTED\tCOMMAND")
		for _, s := range list {
			state := "running"
			if !s.Running {
				state = fmt.Sprintf("exited %d", s.ExitCode)
			}
			started := time.Unix(s.Started, 0).Format(time.DateTime)
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n", s.ID, s.Kind, state, started, strings.Join(s.Argv, " "))
		}
		_ = w.Flush()

	case "session":
		if !need(1, "session REPO [shell|claude|codex]") {
			return 2
		}
		kind := "shell"
		if len(args) > 1 {
			kind = args[1]
		}
		var s proto.SessionInfo
		in := map[string]any{"kind": kind, "cols": 120, "rows": 40}
		if err := c.do("POST", "/v1/repos/"+repoID(args[0])+"/sessions", in, &s); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("session %d (%s) started\n", s.ID, s.Kind)
	}
	return 0
}

// startHint tells how to start the daemon on this system.
var startHint = func() string {
	if runtime.GOOS == "darwin" {
		return "'jad install --now', and see ~/Library/Logs/jad/daemon.log"
	}
	return "'systemctl --user start jad' or 'jad daemon'"
}()
