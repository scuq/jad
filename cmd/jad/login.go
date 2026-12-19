package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"text/tabwriter"

	"github.com/scuq/jad/internal/daemon"
	"github.com/scuq/jad/internal/paths"
	"github.com/scuq/jad/internal/registry"
	"github.com/scuq/jad/internal/secret"
)

func cmdLogin(args []string) int {
	const form = "login ls REPO | login set REPO AGENT KIND SECRET | login rm REPO AGENT\n" +
		"       jad login defaults | login setup AGENT KIND | login import-codex\n" +
		"       jad login default AGENT KIND SECRET | login default rm AGENT"
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	c := newClient(p.DaemonSocket())
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: jad "+form)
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
		var defaults map[string]registry.Login
		if err := c.do("GET", "/v1/logins", nil, &defaults); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "AGENT\tFROM\tKIND\tGIVEN AS\tSECRET\tIN STORE")
		for _, agent := range []string{"claude", "codex"} {
			l, ok := list[i].Logins[agent]
			from := "repo"
			if !ok {
				l, ok = defaults[agent]
				from = "all repos"
			}
			if !ok {
				fmt.Fprintf(w, "%s\t-\t-\t-\t-\t-\n", agent)
				continue
			}
			known := "no"
			if slices.ContainsFunc(secrets, func(s secret.Secret) bool { return s.Name == l.Secret }) {
				known = "yes"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", agent, from, l.Kind, givenAs(l.Kind), l.Secret, known)
		}
		_ = w.Flush()
	case args[0] == "set" && len(args) == 5:
		in := map[string]string{"kind": args[3], "secret": args[4]}
		if err := c.do("PUT", "/v1/repos/"+repoID(args[1])+"/logins/"+args[2], in, nil); err != nil {
			return fail("%v", err)
		}
	case args[0] == "defaults" && len(args) == 1:
		var defaults map[string]registry.Login
		if err := c.do("GET", "/v1/logins", nil, &defaults); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "AGENT\tKIND\tGIVEN AS\tSECRET")
		for _, agent := range []string{"claude", "codex"} {
			if l, ok := defaults[agent]; ok {
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", agent, l.Kind, givenAs(l.Kind), l.Secret)
			} else {
				fmt.Fprintf(w, "%s\t-\t-\t-\n", agent)
			}
		}
		_ = w.Flush()
	case args[0] == "setup" && len(args) == 3:
		v, err := readValue("the " + args[1] + " login")
		if err != nil {
			return fail("%v", err)
		}
		in := map[string]string{"kind": args[2], "value": string(v)}
		clear(v)
		if err := c.do("POST", "/v1/logins/"+args[1]+"/setup", in, nil); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("all repos without an own login use this %s login\n", args[1])
	case args[0] == "import-codex" && len(args) == 1:
		if err := c.do("POST", "/v1/logins/codex/import", nil, nil); err != nil {
			return fail("%v", err)
		}
		fmt.Println("all repos without an own login use the Codex login of this user")
	case args[0] == "default" && len(args) == 3 && args[1] == "rm":
		if err := c.do("DELETE", "/v1/logins/"+args[2], nil, nil); err != nil {
			return fail("%v", err)
		}
	case args[0] == "default" && len(args) == 4:
		in := map[string]string{"kind": args[2], "secret": args[3]}
		if err := c.do("PUT", "/v1/logins/"+args[1], in, nil); err != nil {
			return fail("%v", err)
		}
	case args[0] == "rm" && len(args) == 3:
		if err := c.do("DELETE", "/v1/repos/"+repoID(args[1])+"/logins/"+args[2], nil, nil); err != nil {
			return fail("%v", err)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: jad "+form)
		return 2
	}
	return 0
}

// givenAs names the variable or the file that gives a login to a session.
func givenAs(kind string) string {
	k := daemon.LoginKinds[kind]
	if k.File != "" {
		return "~/" + k.File
	}
	return k.Env
}

func cmdSkills(args []string) int {
	if len(args) != 2 || (args[1] != "on" && args[1] != "off") {
		fmt.Fprintln(os.Stderr, "usage: jad skills REPO on|off")
		return 2
	}
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	c := newClient(p.DaemonSocket())
	id := repoID(args[0])
	if err := c.do("PUT", "/v1/repos/"+id+"/skills", map[string]bool{"on": args[1] == "on"}, nil); err != nil {
		return fail("%v", err)
	}
	var list []daemon.RepoStatus
	if err := c.do("GET", "/v1/repos", nil, &list); err != nil {
		return fail("%v", err)
	}
	for _, st := range list {
		if st.ID == id && st.Container != "" && st.RunSkills != args[1] {
			fmt.Printf("The container runs with skills %s. Stop and start it to use %s.\n", cmp.Or(st.RunSkills, "off"), args[1])
		}
	}
	return 0
}

func cmdChatMode(args []string) int {
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: jad chat-mode REPO default|acceptEdits|plan|auto")
		return 2
	}
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	c := newClient(p.DaemonSocket())
	if err := c.do("PUT", "/v1/repos/"+repoID(args[0])+"/chat-mode", map[string]string{"mode": args[1]}, nil); err != nil {
		return fail("%v", err)
	}
	return 0
}

func cmdGitMode(args []string) int {
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: jad git-mode REPO read-only|guarded|read-write")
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
			fmt.Printf("The container runs with %s. Stop and start it to use %s.\n", cmp.Or(string(st.RunGitMode), "an older jad"), st.GitMode)
		}
	}
	return 0
}
