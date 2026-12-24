package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/scuq/jad/internal/daemon"
	"github.com/scuq/jad/internal/paths"
	"github.com/scuq/jad/internal/registry"
)

// portList is a flag that can repeat: --port 8080 --port 5432.
type portList []int

func (p *portList) String() string { return fmt.Sprint(*p) }

func (p *portList) Set(s string) error {
	n, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("%q is not a port number", s)
	}
	*p = append(*p, n)
	return nil
}

func cmdTest(args []string) int {
	const form = "test ls [REPO] | test start [--for LIFE] [--port N]... [--podman] REPO | test extend [--for LIFE] TEST | test end TEST"
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: jad "+form)
		return 2
	}
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	c := newClient(p.DaemonSocket())
	sub, args := args[0], args[1:]
	fs := flag.NewFlagSet("test "+sub, flag.ContinueOnError)
	life := fs.String("for", "1h", "lifetime: 15m, 1h, 4h, or 8h")
	var ports portList
	podmanMode := fs.Bool("podman", false, "let podman run in the test container: it gets 10 capabilities in its user namespace and /dev/fuse (ADR-026)")
	fs.Var(&ports, "port", "a port of the test container that the repo reaches besides ssh; repeat for more")
	if fs.Parse(args) != nil {
		return 2
	}
	args = fs.Args()
	switch {
	case sub == "ls" && len(args) <= 1:
		var list []daemon.RepoStatus
		if err := c.do("GET", "/v1/repos", nil, &list); err != nil {
			return fail("%v", err)
		}
		parent := ""
		if len(args) == 1 {
			parent = repoID(args[0])
		}
		names := map[string]string{}
		for _, r := range list {
			names[r.ID] = r.Name
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "TEST\tREPO\tSTATE\tSSH\tPORTS\tUNTIL")
		for _, r := range list {
			if r.TestOf == "" || (parent != "" && r.TestOf != parent) {
				continue
			}
			fmt.Fprintf(w, "%s\t%s\t%s\tssh %s\t%s\t%s\n", r.Name, names[r.TestOf], r.State, r.Name,
				dash(strings.Trim(fmt.Sprint(r.TestPorts), "[]")), r.Until.Local().Format(time.DateTime))
		}
		_ = w.Flush()
	case sub == "start" && len(args) == 1:
		var t registry.Repo
		if err := c.do("POST", "/v1/repos/"+repoID(args[0])+"/tests", map[string]any{"for": *life, "ports": ports, "podman": *podmanMode}, &t); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("%s runs until %s. In the repo, run: ssh %s\n", t.Name, t.Until.Local().Format(time.DateTime), t.Name)
		if t.TestPodman {
			fmt.Printf("  podman runs in %s. Image pulls need egress rules of %s, as: jad egress allow %s quay.io\n", t.Name, t.Name, t.Name)
		}
		for _, port := range t.TestPorts {
			fmt.Printf("  port %d: http://%s:%d/ through the proxy of the repo\n", port, t.Name, port)
		}
	case sub == "extend" && len(args) == 1:
		var t registry.Repo
		if err := c.do("POST", "/v1/repos/"+repoID(args[0])+"/test/extend", map[string]string{"for": *life}, &t); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("%s runs until %s\n", t.Name, t.Until.Local().Format(time.DateTime))
	case sub == "end" && len(args) == 1:
		if err := c.do("DELETE", "/v1/repos/"+repoID(args[0])+"/test", nil, nil); err != nil {
			return fail("%v", err)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: jad "+form)
		return 2
	}
	return 0
}
