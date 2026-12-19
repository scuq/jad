package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/term"

	"github.com/scuq/jad/internal/daemon"
	"github.com/scuq/jad/internal/janitor"
	"github.com/scuq/jad/internal/paths"
)

// janitorWarn is the size of a safe clean from which jad doctor warns.
const janitorWarn = 5 << 30

// cmdJanitor runs "jad janitor" and "jad janitor clean" (ADR-017).
func cmdJanitor(args []string) int {
	clean := len(args) > 0 && args[0] == "clean"
	if clean {
		args = args[1:]
	}
	fs := flag.NewFlagSet("janitor", flag.ContinueOnError)
	days := fs.Int("days", janitor.DefaultDays, "Claude data older than DAYS days is old")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	safe := fs.Bool("safe", false, "remove each safe item")
	yes := fs.Bool("yes", false, "do not ask before the removal")
	if fs.Parse(args) != nil || *days < 1 {
		return 2
	}
	ids := fs.Args()
	if !clean && (len(ids) > 0 || *safe || *yes) {
		return fail("give item IDs, --safe, and --yes to 'jad janitor clean'")
	}
	if clean && len(ids) == 0 && !*safe {
		return fail("give item IDs or --safe")
	}
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	c := newClient(p.DaemonSocket())
	c.Timeout = 20 * time.Minute
	q := url.Values{"days": {strconv.Itoa(*days)}, "fresh": {"1"}}
	var rep daemon.JanitorReport
	if err := c.do("GET", "/v1/janitor?"+q.Encode(), nil, &rep); err != nil {
		if strings.HasPrefix(err.Error(), "404") {
			return fail("the daemon is older than this jad: restart it with 'systemctl --user restart jad'")
		}
		return fail("%v", err)
	}
	if !clean {
		if *asJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(rep)
			return 0
		}
		printReport(rep)
		return 0
	}

	pick, err := janitorPick(rep.Items, ids, *safe)
	if err != nil {
		return fail("%v", err)
	}
	if len(pick) == 0 {
		fmt.Println("Nothing to remove.")
		return 0
	}
	var total int64
	fmt.Println("The janitor removes:")
	for _, it := range pick {
		total += it.Bytes
		fmt.Printf("  %s  %8s  %s%s\n", it.ID, humanBytes(it.Bytes), it.Label, repoSuffix(it))
	}
	if !*yes {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return fail("stdin is not a terminal: give --yes")
		}
		fmt.Printf("Remove %d items, %s? [y/N] ", len(pick), humanBytes(total))
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
			fmt.Println("Nothing removed.")
			return 1
		}
	}
	in := map[string]any{"days": *days}
	var send []string
	for _, it := range pick {
		send = append(send, it.ID)
	}
	in["ids"] = send
	var out daemon.JanitorClean
	if err := c.do("POST", "/v1/janitor/clean", in, &out); err != nil {
		return fail("%v", err)
	}
	var freed int64
	failed := 0
	for _, r := range out.Results {
		if r.Error != "" {
			failed++
			fmt.Fprintf(os.Stderr, "jad: %s %s: %s\n", r.ID, r.Label, r.Error)
			continue
		}
		freed += r.Bytes
	}
	fmt.Printf("Removed %d items, %s.\n", len(out.Results)-failed, humanBytes(freed))
	if failed > 0 {
		return 1
	}
	return 0
}

// janitorPick returns the items to remove: the items with the given IDs,
// and each safe item if safe is set. An item with a reason to skip is an
// error if its ID is given, and stays out of a safe clean.
func janitorPick(items []janitor.Item, ids []string, safe bool) ([]janitor.Item, error) {
	byID := map[string]janitor.Item{}
	for _, it := range items {
		byID[it.ID] = it
	}
	var pick []janitor.Item
	for _, id := range ids {
		it, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("no item %s: run 'jad janitor' for the IDs", id)
		}
		if it.Skip != "" {
			return nil, fmt.Errorf("%s %s: %s", id, it.Label, it.Skip)
		}
		pick = append(pick, it)
	}
	if safe {
		for _, it := range items {
			if it.Safe && it.Skip == "" && !slices.Contains(ids, it.ID) {
				pick = append(pick, it)
			}
		}
	}
	return pick, nil
}

func repoSuffix(it janitor.Item) string {
	switch {
	case it.RepoName != "":
		return " [" + it.RepoName + "]"
	case it.Repo != "":
		return " [" + it.Repo + "]"
	}
	return ""
}

func printReport(rep daemon.JanitorReport) {
	fmt.Println("RUNNING")
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	d := rep.Daemon
	fmt.Fprintf(tw, "  daemon\tpid %d\tjad %s, guest %s, since %s\n", d.Pid, d.Version, d.Guest, d.Started.Local().Format("2006-01-02 15:04"))
	fmt.Fprintf(tw, "  proxy\tin the daemon\t%d repos connected, %d rules, %d requests wait\n", rep.Proxy.Repos, rep.Proxy.Rules, rep.Proxy.Requests)
	for _, c := range rep.Containers {
		note := c.RepoName
		switch {
		case c.Legacy:
			note = "a container of aditor"
		case !c.Known:
			note = "unknown repo " + c.Repo
		case c.GuestOld:
			note += ", older guest: restart the repo"
		}
		fmt.Fprintf(tw, "  container\t%s\t%s\t%s\n", c.Name, c.State, note)
	}
	for _, p := range rep.Processes {
		if p.Role == janitor.RoleDaemon || p.Role == janitor.RoleClient {
			continue
		}
		role := p.Role
		if p.Role == janitor.RoleUnknown {
			role = "UNKNOWN: not of this daemon"
		}
		fmt.Fprintf(tw, "  process\tpid %d\t%s\t%s\n", p.Pid, role, p.Args)
	}
	_ = tw.Flush()

	fmt.Printf("\nSPACE (Claude data older than %d days)\n", rep.Days)
	if len(rep.Items) == 0 {
		fmt.Println("  Nothing to remove.")
		return
	}
	tw = tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "  ID\tKIND\tSIZE\tSAFE\tITEM")
	for _, it := range rep.Items {
		size := humanBytes(it.Bytes)
		if it.Partial {
			size = ">" + size
		}
		safe := "no"
		if it.Safe {
			safe = "yes"
		}
		line := it.Label + repoSuffix(it)
		if it.Skip != "" {
			line += " (stays: " + it.Skip + ")"
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\t%s\n", it.ID, it.Kind, size, safe, line)
	}
	_ = tw.Flush()
	fmt.Printf("\nA safe clean frees %s: jad janitor clean --safe\n", humanBytes(rep.Reclaim))
	fmt.Println("Remove an item that is not safe by its ID: jad janitor clean ID")
}

// humanBytes formats n in powers of 1024.
func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
