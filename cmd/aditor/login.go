package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"text/tabwriter"

	"github.com/scuq/aditor/internal/daemon"
	"github.com/scuq/aditor/internal/paths"
	"github.com/scuq/aditor/internal/secret"
)

func cmdLogin(args []string) int {
	const form = "login ls REPO | login set REPO AGENT KIND SECRET | login rm REPO AGENT"
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	c := newClient(p.DaemonSocket())
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: aditor "+form)
		return 2
	}
	switch {
	case args[0] == "ls" && len(args) == 2:
		id := repoID(args[1])
		var list []daemon.RepoStatus
		if err := c.do("GET", "/v1/repos", nil, &list); err != nil {
			return fail("%v", err)
		}
		i := slices.IndexFunc(list, func(r daemon.RepoStatus) bool { return r.ID == id })
		if i < 0 {
			return fail("no such repo: %s", args[1])
		}
		var secrets []secret.Secret
		if err := c.do("GET", "/v1/secrets", nil, &secrets); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "AGENT\tKIND\tVARIABLE\tSECRET\tIN STORE")
		for _, agent := range []string{"claude", "codex"} {
			l, ok := list[i].Logins[agent]
			if !ok {
				fmt.Fprintf(w, "%s\t-\t-\t-\t-\n", agent)
				continue
			}
			known := "no"
			if slices.ContainsFunc(secrets, func(s secret.Secret) bool { return s.Name == l.Secret }) {
				known = "yes"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", agent, l.Kind, daemon.LoginKinds[l.Kind].Env, l.Secret, known)
		}
		_ = w.Flush()
	case args[0] == "set" && len(args) == 5:
		in := map[string]string{"kind": args[3], "secret": args[4]}
		if err := c.do("PUT", "/v1/repos/"+repoID(args[1])+"/logins/"+args[2], in, nil); err != nil {
			return fail("%v", err)
		}
	case args[0] == "rm" && len(args) == 3:
		if err := c.do("DELETE", "/v1/repos/"+repoID(args[1])+"/logins/"+args[2], nil, nil); err != nil {
			return fail("%v", err)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: aditor "+form)
		return 2
	}
	return 0
}

func cmdGitMode(args []string) int {
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: aditor git-mode REPO read-only|guarded|read-write")
		return 2
	}
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	c := newClient(p.DaemonSocket())
	id := repoID(args[0])
	if err := c.do("PUT", "/v1/repos/"+id+"/git-mode", map[string]string{"mode": args[1]}, nil); err != nil {
		return fail("%v", err)
	}
	var list []daemon.RepoStatus
	if err := c.do("GET", "/v1/repos", nil, &list); err != nil {
		return fail("%v", err)
	}
	for _, st := range list {
		if st.ID == id && st.Container != "" && st.RunGitMode != st.GitMode {
			fmt.Printf("The container runs with %s. Stop and start it to use %s.\n", cmp.Or(string(st.RunGitMode), "an older aditor"), st.GitMode)
		}
	}
	return 0
}
