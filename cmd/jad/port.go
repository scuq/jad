package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"

	"github.com/scuq/jad/internal/daemon"
	"github.com/scuq/jad/internal/paths"
)

func cmdPort(args []string) int {
	const form = "port ls REPO | port add [--host-port N] REPO PORT | port rm REPO PORT"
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
	fs := flag.NewFlagSet("port "+sub, flag.ContinueOnError)
	hostPort := fs.Int("host-port", 0, "the port on 127.0.0.1 of the host; the same port, or a free one, if not given")
	if fs.Parse(args) != nil {
		return 2
	}
	args = fs.Args()
	switch {
	case sub == "ls" && len(args) == 1:
		var st daemon.PortsState
		if err := c.do("GET", "/v1/repos/"+repoID(args[0])+"/ports", nil, &st); err != nil {
			return fail("%v", err)
		}
		fwd := map[int]daemon.Forward{}
		for _, f := range st.Forwards {
			fwd[f.Port] = f
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "PORT\tPROCESS\tLISTENS ON\tFORWARD")
		for _, l := range st.Listening {
			f, ok := fwd[l.Port]
			to := "-"
			if ok {
				to = f.URL
				delete(fwd, l.Port)
			}
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\n", l.Port, dash(l.Process), l.Addr, to)
		}
		for _, f := range st.Forwards {
			if _, left := fwd[f.Port]; left {
				fmt.Fprintf(w, "%d\t-\tnothing listens\t%s\n", f.Port, f.URL)
			}
		}
		_ = w.Flush()
		if !st.Known {
			fmt.Fprintln(os.Stderr, "jad: the guest reported no ports: start the repo, or restart it after an upgrade of jad")
		}
	case sub == "add" && len(args) == 2:
		port, err := strconv.Atoi(args[1])
		if err != nil {
			return fail("the port %q is not a number", args[1])
		}
		var f daemon.Forward
		if err := c.do("POST", "/v1/repos/"+repoID(args[0])+"/ports", map[string]int{"port": port, "host_port": *hostPort}, &f); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("port %d of the container is at %s\n", f.Port, f.URL)
	case sub == "rm" && len(args) == 2:
		if err := c.do("DELETE", "/v1/repos/"+repoID(args[0])+"/ports/"+args[1], nil, nil); err != nil {
			return fail("%v", err)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: jad "+form)
		return 2
	}
	return 0
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
