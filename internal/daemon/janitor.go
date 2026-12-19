package daemon

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/scuq/jad/internal/guestbin"
	"github.com/scuq/jad/internal/janitor"
	"github.com/scuq/jad/internal/podman"
	"github.com/scuq/jad/internal/registry"
	"github.com/scuq/jad/internal/version"
)

// JanitorDaemon is this daemon, in a janitor report.
type JanitorDaemon struct {
	Pid     int       `json:"pid"`
	Version string    `json:"version"`
	Guest   string    `json:"guest"`
	Started time.Time `json:"started"`
	Socket  string    `json:"socket"`
}

// JanitorProxy is the egress proxy, in a janitor report.
type JanitorProxy struct {
	Repos    int `json:"repos"`    // the repos with an open proxy socket
	Rules    int `json:"rules"`    // the rules of all repos
	Requests int `json:"requests"` // the connections that wait for an answer
}

// JanitorReport is the answer of GET /v1/janitor (ADR-017).
type JanitorReport struct {
	Scanned    time.Time               `json:"scanned"`
	Days       int                     `json:"days"`
	Daemon     JanitorDaemon           `json:"daemon"`
	Proxy      JanitorProxy            `json:"proxy"`
	Containers []janitor.ContainerInfo `json:"containers"`
	Processes  []janitor.Process       `json:"processes"`
	Items      []janitor.Item          `json:"items"`
	Reclaim    int64                   `json:"reclaim"` // the bytes of a safe clean
}

// JanitorClean is the answer of POST /v1/janitor/clean.
type JanitorClean struct {
	Results []janitor.Result `json:"results"`
	Report  JanitorReport    `json:"report"`
}

// janitorScanTime limits the count of the bytes in one scan.
const janitorScanTime = 30 * time.Second

// janitorCache is how long a report stays valid without fresh.
const janitorCache = time.Minute

// janitorDeps collects the inputs of a scan, and the pids of the guests.
func (d *Daemon) janitorDeps(ctx context.Context, days int) (janitor.Deps, map[int]string, error) {
	all, err := d.Status(ctx)
	if err != nil {
		return janitor.Deps{}, nil, err
	}
	deps := janitor.Deps{
		StateDir: filepath.Dir(d.opt.Paths.RepoState("x")), GuestDir: filepath.Dir(d.guestPath),
		GuestInUse: map[string]bool{d.guestPath: true}, Home: d.opt.Paths.Home, Days: days,
		HomeVolume: HomeVolume, LegacyVolume: legacyHomeVolume,
		LegacyCopied: func(id string) bool { _, err := os.Stat(d.homeCopied(id)); return err == nil },
	}
	if s, ok := d.opt.Runtime.(podman.Store); ok {
		if _, none := d.opt.Runtime.(podman.None); !none {
			deps.Store = s
		}
	}
	for _, st := range all {
		run := st.State == "running"
		deps.Repos = append(deps.Repos, janitor.Repo{ID: st.ID, Name: st.Name, Path: st.Path, Host: st.Host, Running: run})
		if st.Host && run {
			if p, err := d.opt.Host.Program(ctx, HostUnit(st.ID)); err == nil && p != "" {
				deps.GuestInUse[p] = true
			}
		}
	}
	pids := map[int]string{}
	d.mu.Lock()
	for id, in := range d.inst {
		in.mu.Lock()
		if in.pid > 0 {
			pids[in.pid] = id
		}
		in.mu.Unlock()
	}
	d.mu.Unlock()
	return deps, pids, nil
}

// Janitor returns the report of the janitor. It gives the last report if
// it is younger than a minute and has the same days, unless fresh is set.
func (d *Daemon) Janitor(ctx context.Context, days int, fresh bool) (JanitorReport, error) {
	if days <= 0 {
		days = janitor.DefaultDays
	}
	d.jmu.Lock()
	defer d.jmu.Unlock()
	if !fresh && d.jlast != nil && d.jlast.Days == days && time.Since(d.jlast.Scanned) < janitorCache {
		return *d.jlast, nil
	}
	rep, err := d.janitorScan(ctx, days)
	if err != nil {
		return JanitorReport{}, err
	}
	d.jlast = &rep
	return rep, nil
}

// janitorScan makes a report. The caller holds jmu.
func (d *Daemon) janitorScan(ctx context.Context, days int) (JanitorReport, error) {
	deps, pids, err := d.janitorDeps(ctx, days)
	if err != nil {
		return JanitorReport{}, err
	}
	rep := JanitorReport{
		Scanned: time.Now(), Days: days,
		Daemon: JanitorDaemon{
			Pid: os.Getpid(), Version: version.Version, Guest: guestbin.Hash(),
			Started: d.started, Socket: d.opt.Paths.DaemonSocket(),
		},
		Proxy: JanitorProxy{Requests: len(d.egress.Requests())},
	}
	d.mu.Lock()
	rep.Proxy.Repos = len(d.inst)
	d.mu.Unlock()
	for _, r := range deps.Repos {
		rep.Proxy.Rules += len(d.egress.Rules(r.ID))
	}
	if rep.Containers, err = janitor.Containers(ctx, deps, guestbin.Hash()); err != nil {
		return JanitorReport{}, err
	}
	rep.Processes = janitor.Processes(pids, os.Getpid())
	// A binary that a process runs stays, whatever started the process.
	for _, p := range rep.Processes {
		deps.GuestInUse[strings.TrimSuffix(p.Exe, " (deleted)")] = true
	}
	sctx, cancel := context.WithTimeout(ctx, janitorScanTime)
	defer cancel()
	if rep.Items, err = janitor.Scan(sctx, deps); err != nil {
		return JanitorReport{}, err
	}
	if rep.Items == nil {
		rep.Items = []janitor.Item{}
	}
	rep.Reclaim = janitor.Reclaim(rep.Items)
	return rep, nil
}

// CleanJanitor removes the items with the given IDs, or each safe item if
// safe is set (ADR-017). No repo starts or stops while it runs. Each
// removal goes to the audit log.
func (d *Daemon) CleanJanitor(ctx context.Context, ids []string, safe bool, days int) (JanitorClean, error) {
	if days <= 0 {
		days = janitor.DefaultDays
	}
	d.jmu.Lock()
	defer d.jmu.Unlock()
	repos := d.reg.List()
	slices.SortFunc(repos, func(a, b registry.Repo) int { return strings.Compare(a.ID, b.ID) })
	for _, r := range repos {
		defer d.lockRepo(r.ID)()
	}
	deps, _, err := d.janitorDeps(ctx, days)
	if err != nil {
		return JanitorClean{}, err
	}
	res, err := janitor.Clean(ctx, deps, ids, safe)
	if err != nil {
		return JanitorClean{}, err
	}
	for _, r := range res {
		var rerr error
		if r.Error != "" {
			rerr = errors.New(r.Error)
		}
		d.record("user", "janitor.remove", "", map[string]any{"kind": r.Kind, "label": r.Label, "bytes": r.Bytes, "id": r.ID}, rerr)
	}
	rep, err := d.janitorScan(ctx, days)
	if err != nil {
		return JanitorClean{}, err
	}
	d.jlast = &rep
	if res == nil {
		res = []janitor.Result{}
	}
	return JanitorClean{Results: res, Report: rep}, nil
}

func (d *Daemon) hJanitor(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	rep, err := d.Janitor(r.Context(), days, r.URL.Query().Get("fresh") == "1")
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (d *Daemon) hJanitorClean(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs  []string `json:"ids"`
		Safe bool     `json:"safe"`
		Days int      `json:"days"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	// A large cache takes a while to remove. The clean goes on if the
	// client goes away.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Minute)
	defer cancel()
	out, err := d.CleanJanitor(ctx, in.IDs, in.Safe, in.Days)
	if errors.Is(err, janitor.ErrUnknownItem) || errors.Is(err, janitor.ErrNothing) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
