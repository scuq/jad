package main

import (
	"flag"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/scuq/jad/internal/egress"
	"github.com/scuq/jad/internal/paths"
)

func cmdEgress(args []string) int {
	const form = "egress ls|allow|revoke|extend|share|log|requests|answer ..."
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
	fs := flag.NewFlagSet("egress "+sub, flag.ContinueOnError)
	life := fs.String("for", "15m", "lifetime: "+fmt.Sprint(egress.Lifetimes))
	private := fs.Bool("private", false, "also let the rule reach private addresses")
	all := fs.Bool("all", false, "the rules for all repos, in place of REPO (ADR-027)")
	if fs.Parse(args) != nil {
		return 2
	}
	args = fs.Args()
	// rulesPath is the path of the rules of the repo in args[0], or with
	// --all of the rules for all repos. It returns the other arguments.
	rulesPath := func() (string, []string) {
		if *all {
			return "/v1/egress/rules", args
		}
		if len(args) == 0 {
			return "", nil
		}
		return "/v1/repos/" + repoID(args[0]) + "/egress/rules", args[1:]
	}
	usage := func(f string) int {
		fmt.Fprintln(os.Stderr, "usage: jad egress "+f)
		return 2
	}

	switch sub {
	case "ls":
		path, rest := rulesPath()
		if path == "" || len(rest) != 0 {
			return usage("ls REPO | ls --all")
		}
		var rules []egress.Rule
		if err := c.do("GET", path, nil, &rules); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "RULE\tHOST\tPORT\tUNTIL\tSOURCE\tFOR")
		for _, r := range rules {
			until := "permanent"
			switch {
			case r.UntilStop:
				until = "container stops"
			case !r.Until.IsZero():
				until = r.Until.Local().Format(time.DateTime)
			}
			if r.Private {
				until += ", private"
			}
			scope := "this repo"
			if r.Repo == "" || r.Repo == egress.AllRepos {
				scope = "all repos"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", r.ID, r.Host, egress.Port(r.Port), until, r.Source, scope)
		}
		_ = w.Flush()

	case "allow":
		path, rest := rulesPath()
		if path == "" || len(rest) != 1 {
			return usage("allow [--for LIFE] [--private] REPO|--all HOST[:PORT]")
		}
		in := map[string]any{"target": rest[0], "for": *life, "private": *private}
		var r egress.Rule
		if err := c.do("POST", path, in, &r); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("rule %s: %s:%s for %s\n", r.ID, r.Host, egress.Port(r.Port), *life)

	case "revoke":
		path, rest := rulesPath()
		if path == "" || len(rest) != 1 {
			return usage("revoke REPO|--all RULE")
		}
		if err := c.do("DELETE", path+"/"+rest[0], nil, nil); err != nil {
			return fail("%v", err)
		}

	case "extend":
		path, rest := rulesPath()
		if path == "" || len(rest) != 1 {
			return usage("extend [--for LIFE] REPO|--all RULE")
		}
		var r egress.Rule
		if err := c.do("POST", path+"/"+rest[0]+"/extend", map[string]string{"for": *life}, &r); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("rule %s: %s:%s for %s from now\n", r.ID, r.Host, egress.Port(r.Port), *life)

	case "share":
		if len(args) != 2 || *all {
			return usage("share REPO RULE")
		}
		var r egress.Rule
		if err := c.do("POST", "/v1/repos/"+repoID(args[0])+"/egress/rules/"+args[1]+"/share", nil, &r); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("rule %s: %s:%s is now a rule for all repos\n", r.ID, r.Host, egress.Port(r.Port))

	case "log":
		if len(args) != 1 {
			return usage("log REPO")
		}
		var log []egress.LogEntry
		if err := c.do("GET", "/v1/repos/"+repoID(args[0])+"/egress/log", nil, &log); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "TIME\tVERDICT\tHOST\tPORT\tRULE\tREASON")
		for _, e := range log {
			verdict := "refused"
			if e.Allowed {
				verdict = "allowed"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\t%s\n", e.Time.Local().Format(time.TimeOnly), verdict, e.Host, e.Port, e.Rule, e.Reason)
		}
		_ = w.Flush()

	case "requests":
		var reqs []egress.Request
		if err := c.do("GET", "/v1/egress/requests", nil, &reqs); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "REQUEST\tREPO\tHOST\tPORT\tWAITING")
		for _, r := range reqs {
			fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%d\n", r.ID, r.Repo, r.Host, r.Port, r.Count)
		}
		_ = w.Flush()

	case "answer":
		if len(args) != 2 || (args[1] != "allow" && args[1] != "deny") {
			return usage("answer [--for LIFE] [--all] REQUEST allow|deny")
		}
		in := map[string]any{"allow": args[1] == "allow", "for": *life, "all": *all}
		if err := c.do("POST", "/v1/egress/requests/"+args[0], in, nil); err != nil {
			return fail("%v", err)
		}

	default:
		fmt.Fprintln(os.Stderr, "usage: jad "+form)
		return 2
	}
	return 0
}
