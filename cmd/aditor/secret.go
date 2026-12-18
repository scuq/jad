package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"golang.org/x/term"

	"github.com/scuq/aditor/internal/lifetime"
	"github.com/scuq/aditor/internal/paths"
	"github.com/scuq/aditor/internal/secret"
)

func cmdSecret(args []string) int {
	const form = "secret ls|set|rm|grants|grant|revoke|extend|requests|answer ..."
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: aditor "+form)
		return 2
	}
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	c := newClient(p.DaemonSocket())
	sub, args := args[0], args[1:]
	fs := flag.NewFlagSet("secret "+sub, flag.ContinueOnError)
	life := fs.String("for", "15m", "lifetime: "+fmt.Sprint(lifetime.Names))
	if fs.Parse(args) != nil {
		return 2
	}
	args = fs.Args()
	usage := func(f string) int {
		fmt.Fprintln(os.Stderr, "usage: aditor secret "+f)
		return 2
	}

	switch sub {
	case "ls":
		var list []secret.Secret
		if err := c.do("GET", "/v1/secrets", nil, &list); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "NAME\tBYTES\tCHANGED")
		for _, s := range list {
			fmt.Fprintf(w, "%s\t%d\t%s\n", s.Name, s.Size, s.Updated.Local().Format(time.DateTime))
		}
		_ = w.Flush()

	case "set":
		if len(args) != 1 {
			return usage("set NAME < FILE")
		}
		if err := secret.ValidName(args[0]); err != nil {
			return fail("%v", err)
		}
		v, err := readValue(args[0])
		if err != nil {
			return fail("%v", err)
		}
		err = c.do("PUT", "/v1/secrets/"+args[0], map[string]string{"value": string(v)}, nil)
		clear(v)
		if err != nil {
			return fail("%v", err)
		}

	case "rm":
		if len(args) != 1 {
			return usage("rm NAME")
		}
		if err := c.do("DELETE", "/v1/secrets/"+args[0], nil, nil); err != nil {
			return fail("%v", err)
		}

	case "grants":
		path := "/v1/secrets/grants"
		switch len(args) {
		case 0:
		case 1:
			path = "/v1/repos/" + repoID(args[0]) + "/secrets"
		default:
			return usage("grants [REPO]")
		}
		var list []secret.Grant
		if err := c.do("GET", path, nil, &list); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "GRANT\tREPO\tNAME\tUNTIL\tSOURCE")
		for _, g := range list {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", g.ID, g.Repo, g.Name, until(g), g.Source)
		}
		_ = w.Flush()

	case "grant":
		if len(args) != 2 {
			return usage("grant [--for LIFE] REPO NAME")
		}
		var g secret.Grant
		if err := c.do("POST", "/v1/repos/"+repoID(args[0])+"/secrets", map[string]string{"name": args[1], "for": *life}, &g); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("grant %s: %s until %s\n", g.ID, g.Name, until(g))

	case "revoke":
		if len(args) != 2 {
			return usage("revoke REPO GRANT")
		}
		if err := c.do("DELETE", "/v1/repos/"+repoID(args[0])+"/secrets/"+args[1], nil, nil); err != nil {
			return fail("%v", err)
		}

	case "extend":
		if len(args) != 2 {
			return usage("extend [--for LIFE] REPO GRANT")
		}
		var g secret.Grant
		if err := c.do("POST", "/v1/repos/"+repoID(args[0])+"/secrets/"+args[1]+"/extend", map[string]string{"for": *life}, &g); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("grant %s: %s until %s\n", g.ID, g.Name, until(g))

	case "requests":
		var reqs []secret.Request
		if err := c.do("GET", "/v1/secrets/requests", nil, &reqs); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "REQUEST\tREPO\tNAME\tIN STORE\tWAITING")
		for _, r := range reqs {
			known := "no"
			if r.Known {
				known = "yes"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\n", r.ID, r.Repo, r.Name, known, r.Count)
		}
		_ = w.Flush()

	case "answer":
		if len(args) != 2 || (args[1] != "allow" && args[1] != "deny") {
			return usage("answer [--for LIFE] REQUEST allow|deny")
		}
		in := map[string]any{"allow": args[1] == "allow", "for": *life}
		var g *secret.Grant
		if err := c.do("POST", "/v1/secrets/requests/"+args[0], in, &g); err != nil {
			return fail("%v", err)
		}
		if g != nil {
			fmt.Printf("grant %s: %s until %s\n", g.ID, g.Name, until(*g))
		}

	default:
		fmt.Fprintln(os.Stderr, "usage: aditor "+form)
		return 2
	}
	return 0
}

func until(g secret.Grant) string {
	switch {
	case g.UntilStop:
		return "container stops"
	case g.Until.IsZero():
		return "permanent"
	}
	return g.Until.Local().Format(time.DateTime)
}

// readValue reads a secret from a prompt with no echo if stdin is a
// terminal, else all of stdin. It removes one line end at the end, which
// echo and most editors add.
func readValue(name string) ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		fmt.Fprintf(os.Stderr, "value of %s: ", name)
		v, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		return v, err
	}
	v, err := io.ReadAll(io.LimitReader(os.Stdin, secret.MaxValue+2))
	if err != nil {
		return nil, err
	}
	v = bytes.TrimSuffix(v, []byte("\n"))
	v = bytes.TrimSuffix(v, []byte("\r"))
	return v, nil
}
