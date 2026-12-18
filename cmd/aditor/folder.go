package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"
	"time"

	"github.com/scuq/aditor/internal/folder"
	"github.com/scuq/aditor/internal/lifetime"
	"github.com/scuq/aditor/internal/paths"
)

func cmdFolder(args []string) int {
	const form = "folder ls REPO | folder grant [--for LIFE] [--write] REPO DIR | folder revoke REPO GRANT | folder extend [--for LIFE] REPO GRANT"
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
	fs := flag.NewFlagSet("folder "+sub, flag.ContinueOnError)
	life := fs.String("for", "1h", "lifetime: "+fmt.Sprint(lifetime.Names))
	write := fs.Bool("write", false, "let the container change the folder")
	if fs.Parse(args) != nil {
		return 2
	}
	args = fs.Args()
	switch {
	case sub == "ls" && len(args) == 1:
		var list []folder.Grant
		if err := c.do("GET", "/v1/repos/"+repoID(args[0])+"/folders", nil, &list); err != nil {
			return fail("%v", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "GRANT\tIN CONTAINER\tACCESS\tUNTIL\tHOST FOLDER")
		for _, g := range list {
			until := "permanent"
			switch {
			case g.UntilStop:
				until = "container stops"
			case !g.Until.IsZero():
				until = g.Until.Local().Format(time.DateTime)
			}
			access := "read-only"
			if g.Write {
				access = "read-write"
			}
			fmt.Fprintf(w, "%s\t%s/%s\t%s\t%s\t%s\n", g.ID, folder.Dir, g.Name, access, until, g.Path)
		}
		_ = w.Flush()
	case sub == "grant" && len(args) == 2:
		dir, err := filepath.Abs(args[1])
		if err != nil {
			return fail("%v", err)
		}
		var g folder.Grant
		in := map[string]any{"path": dir, "write": *write, "for": *life}
		if err := c.do("POST", "/v1/repos/"+repoID(args[0])+"/folders", in, &g); err != nil {
			return fail("%v", err)
		}
		fmt.Printf("%s: %s at %s/%s\n", g.ID, g.Path, folder.Dir, g.Name)
	case sub == "revoke" && len(args) == 2:
		if err := c.do("DELETE", "/v1/repos/"+repoID(args[0])+"/folders/"+args[1], nil, nil); err != nil {
			return fail("%v", err)
		}
	case sub == "extend" && len(args) == 2:
		if err := c.do("POST", "/v1/repos/"+repoID(args[0])+"/folders/"+args[1]+"/extend", map[string]string{"for": *life}, nil); err != nil {
			return fail("%v", err)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: aditor "+form)
		return 2
	}
	return 0
}
