package main

import (
	"flag"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/scuq/aditor/internal/egress"
	"github.com/scuq/aditor/internal/paths"
)

func cmdEgress(args []string) int {
	const form = "egress ls|allow|revoke|log|requests|answer ..."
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
	fs := flag.NewFlagSet("egress "+sub, flag.ContinueOnError)
	life := fs.String("for", "15m", "lifetime: "+fmt.Sprint(egress.Lifetimes))
	private := fs.Bool("private", false, "also let the rule reach private addresses")
	if fs.Parse(args) != nil {
		return 2
	}
	args = fs.Args()
	usage := func(f string) int {
		fmt.Fprintln(os.Stderr, "usage: aditor egress "+f)
		return 2
	}

	switch sub {
	case "ls":
		if len(args) != 1 {
			return usage("ls REPO")
		}
		var rules []egress.Rule
		if err := c.do("GET", "/v1/repos/"+repoID(args[0])+"/egress/rules", nil, &rules); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "RULE\tHOST\tPORT\tUNTIL\tSOURCE")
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
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.ID, r.Host, egress.Port(r.Port), until, r.Source)
		}
		_ = w.Flush()

	case "allow":
		if len(args) != 2 {
			return usage("allow [--for LIFE] [--private] REPO HOST[:PORT]")
		}
		in := map[string]any{"target": args[1], "for": *life, "private": *private}
		var r egress.Rule
		if err := c.do("POST", "/v1/repos/"+repoID(args[0])+"/egress/rules", in, &r); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("rule %s: %s:%s for %s\n", r.ID, r.Host, egress.Port(r.Port), *life)

	case "revoke":
		if len(args) != 2 {
			return usage("revoke REPO RULE")
		}
		if err := c.do("DELETE", "/v1/repos/"+repoID(args[0])+"/egress/rules/"+args[1], nil, nil); err != nil {
			return fail("%v", err)
		}

	case "extend":
		if len(args) != 2 {
			return usage("extend [--for LIFE] REPO RULE")
		}
		var r egress.Rule
		if err := c.do("POST", "/v1/repos/"+repoID(args[0])+"/egress/rules/"+args[1]+"/extend", map[string]string{"for": *life}, &r); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("rule %s: %s:%s for %s from now\n", r.ID, r.Host, egress.Port(r.Port), *life)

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
			return usage("answer [--for LIFE] REQUEST allow|deny")
		}
		in := map[string]any{"allow": args[1] == "allow", "for": *life}
		if err := c.do("POST", "/v1/egress/requests/"+args[0], in, nil); err != nil {
			return fail("%v", err)
		}

	default:
		fmt.Fprintln(os.Stderr, "usage: aditor "+form)
		return 2
	}
	return 0
}
