package egress

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/scuq/jad/internal/fsutil"
)

//go:embed default.txt
var defaultFile []byte

const (
	// askTimeout is the wait for the answer of the user. Most clients give
	// up on a proxy after 30 s to 60 s.
	askTimeout = 30 * time.Second
	// denyMemory is how long a refusal by the user answers the same request
	// again, so that a client that tries again does not ask again at once.
	denyMemory = time.Minute
	// logSize is the number of connections that the log of a repo keeps.
	logSize     = 500
	fileVersion = 1
)

// AllRepos is the repo of a rule for all repos (ADR-027). Unlike a default
// rule, it has an end, a revoke, and an entry in the audit log.
const AllRepos = "*"

// Errors of the manager.
var (
	ErrNoRule    = errors.New("no such rule")
	ErrNoRequest = errors.New("no such request, or it has an answer already")
)

// Options configure a Manager. Tests replace Resolve, Dial, and LocalAddrs.
type Options struct {
	StatePath    string // the rules of the repos
	DefaultsPath string // the default rules, made from default.txt if missing
	Audit        func(actor, action, repo string, detail map[string]any, err error)
	Log          *slog.Logger
	AskTimeout   time.Duration
	Resolve      func(ctx context.Context, host string) ([]netip.Addr, error)
	Dial         func(ctx context.Context, addr netip.AddrPort) (net.Conn, error)
	LocalAddrs   func() []netip.Addr
	// Route connects a name that is no host of the network, as a test
	// container of the repo (ADR-024). It reports false for each other
	// name, which then goes through the rules. An error of Refuse is a
	// refusal.
	Route func(ctx context.Context, repo, host string, port int) (net.Conn, bool, error)
	// OnChange is called after a change of the rules or the requests.
	OnChange func()
}

// Request is a connection that waits for the answer of the user.
type Request struct {
	ID    string    `json:"id"`
	Repo  string    `json:"repo"`
	Host  string    `json:"host"`
	Port  int       `json:"port"`
	First time.Time `json:"first"`
	// Deadline is the end of the wait: a request with no answer by then is
	// refused.
	Deadline time.Time `json:"deadline"`
	Count    int       `json:"count"` // connections that wait for this answer

	done    chan struct{}
	timer   *time.Timer
	allowed bool
	reason  string
}

// LogEntry is one connection.
type LogEntry struct {
	Time    time.Time `json:"time"`
	Host    string    `json:"host"`
	Port    int       `json:"port"`
	Allowed bool      `json:"allowed"`
	Rule    string    `json:"rule,omitempty"`
	Reason  string    `json:"reason,omitempty"`
}

// Manager holds the rules, the requests, and the open tunnels.
type Manager struct {
	opt Options

	mu       sync.Mutex
	defaults []Rule
	rules    map[string]Rule     // the rules of the repos, by ID
	pending  map[string]*Request // by ID
	denied   map[string]time.Time
	tunnels  map[string]map[*tunnel]struct{} // by rule ID
	logs     map[string][]LogEntry           // by repo
	timer    *time.Timer
}

type fileData struct {
	Version int    `json:"version"`
	Rules   []Rule `json:"rules"`
}

// New reads the default rules and the rules of the repos. It drops the
// rules that ended while no daemon ran, before any proxy can use them.
func New(opt Options) (*Manager, error) {
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	if opt.Audit == nil {
		opt.Audit = func(string, string, string, map[string]any, error) {}
	}
	opt.AskTimeout = cmp.Or(opt.AskTimeout, askTimeout)
	if opt.Resolve == nil {
		opt.Resolve = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	if opt.Dial == nil {
		opt.Dial = func(ctx context.Context, a netip.AddrPort) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", a.String())
		}
	}
	if opt.LocalAddrs == nil {
		opt.LocalAddrs = hostAddrs
	}
	m := &Manager{
		opt: opt, rules: map[string]Rule{}, pending: map[string]*Request{},
		denied: map[string]time.Time{}, tunnels: map[string]map[*tunnel]struct{}{},
		logs: map[string][]LogEntry{},
	}
	if err := m.loadDefaults(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(opt.StatePath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		var f fileData
		if err := json.Unmarshal(data, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", opt.StatePath, err)
		}
		if f.Version != fileVersion {
			return nil, fmt.Errorf("%s: version %d, this jad reads version %d", opt.StatePath, f.Version, fileVersion)
		}
		now := time.Now()
		for _, r := range f.Rules {
			if !r.Active(now) {
				opt.Audit("daemon", "egress.expire", r.Repo, ruleDetail(r), nil)
				continue
			}
			m.rules[r.ID] = r
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.saveLocked(); err != nil {
		return nil, err
	}
	m.scheduleLocked()
	return m, nil
}

func (m *Manager) loadDefaults() error {
	data, err := os.ReadFile(m.opt.DefaultsPath)
	if errors.Is(err, fs.ErrNotExist) {
		data = defaultFile
		if err := fsutil.WriteAtomic(m.opt.DefaultsPath, data, 0o600); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if i := bytes.IndexByte([]byte(line), '#'); i >= 0 {
			line = line[:i]
		}
		if len(bytes.TrimSpace([]byte(line))) == 0 {
			continue
		}
		host, port, err := ParseTarget(line)
		if err != nil {
			return fmt.Errorf("%s:%d: %w", m.opt.DefaultsPath, n, err)
		}
		m.defaults = append(m.defaults, Rule{
			ID: "default-" + strconv.Itoa(len(m.defaults)+1), Host: host, Port: port, Source: "default",
		})
	}
	return sc.Err()
}

// Close stops the timer. The open tunnels end with the process.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.timer != nil {
		m.timer.Stop()
	}
}

func (m *Manager) notify() {
	if m.opt.OnChange != nil {
		m.opt.OnChange()
	}
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func ruleDetail(r Rule) map[string]any {
	d := map[string]any{"rule": r.ID, "host": r.Host, "port": r.Port}
	if r.Private {
		d["private"] = true
	}
	if !r.Until.IsZero() {
		d["until"] = r.Until.UTC().Format(time.RFC3339)
	}
	if r.UntilStop {
		d["until_stop"] = true
	}
	return d
}

// saveLocked writes the rules of the repos. The caller holds mu.
func (m *Manager) saveLocked() error {
	f := fileData{Version: fileVersion, Rules: make([]Rule, 0, len(m.rules))}
	for _, r := range m.rules {
		f.Rules = append(f.Rules, r)
	}
	slices.SortFunc(f.Rules, func(a, b Rule) int { return cmp.Compare(a.ID, b.ID) })
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(m.opt.StatePath, append(data, '\n'), 0o600)
}

// scheduleLocked sets the timer to the next end of a rule.
func (m *Manager) scheduleLocked() {
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
	var next time.Time
	for _, r := range m.rules {
		if !r.Until.IsZero() && (next.IsZero() || r.Until.Before(next)) {
			next = r.Until
		}
	}
	if !next.IsZero() {
		m.timer = time.AfterFunc(max(time.Until(next), 0), m.expire)
	}
}

// expire removes the rules that ended and closes their tunnels. A rule is
// out of force at its end also before this runs: findLocked checks it.
func (m *Manager) expire() {
	m.mu.Lock()
	now := time.Now()
	var gone []Rule
	for id, r := range m.rules {
		if !r.Active(now) {
			gone = append(gone, r)
			delete(m.rules, id)
		}
	}
	var err error
	if len(gone) > 0 {
		err = m.saveLocked()
	}
	var tuns []*tunnel
	for _, r := range gone {
		tuns = append(tuns, m.takeTunnelsLocked(r.ID)...)
	}
	m.scheduleLocked()
	m.mu.Unlock()
	for _, t := range tuns {
		t.close()
	}
	for _, r := range gone {
		m.opt.Audit("daemon", "egress.expire", r.Repo, ruleDetail(r), err)
	}
	if len(gone) > 0 {
		m.notify()
	}
}

// removeWhere removes the repo rules for which drop reports true, and
// closes their tunnels.
func (m *Manager) removeWhere(actor, action string, drop func(Rule) bool) {
	m.mu.Lock()
	var gone []Rule
	for id, r := range m.rules {
		if drop(r) {
			gone = append(gone, r)
			delete(m.rules, id)
		}
	}
	if len(gone) == 0 {
		m.mu.Unlock()
		return
	}
	err := m.saveLocked()
	var tuns []*tunnel
	for _, r := range gone {
		tuns = append(tuns, m.takeTunnelsLocked(r.ID)...)
	}
	m.scheduleLocked()
	m.mu.Unlock()
	for _, t := range tuns {
		t.close()
	}
	for _, r := range gone {
		m.opt.Audit(actor, action, r.Repo, ruleDetail(r), err)
	}
	m.notify()
}

// EndRepo removes the rules of the repo that end when its container stops.
func (m *Manager) EndRepo(repo string) {
	m.removeWhere("daemon", "egress.expire", func(r Rule) bool { return r.Repo == repo && r.UntilStop })
}

// KeepStopRules removes the rules that end when a container stops, except
// those of the repos in running.
func (m *Manager) KeepStopRules(running map[string]bool) {
	m.removeWhere("daemon", "egress.expire", func(r Rule) bool { return r.UntilStop && !running[r.Repo] })
}

// RemoveRepo removes all rules of the repo and refuses its requests.
func (m *Manager) RemoveRepo(repo string) {
	m.removeWhere("user", "egress.revoke", func(r Rule) bool { return r.Repo == repo })
	m.mu.Lock()
	var reqs []*Request
	for _, req := range m.pending {
		if req.Repo == repo {
			reqs = append(reqs, req)
		}
	}
	m.mu.Unlock()
	for _, req := range reqs {
		_, _ = m.Answer(req.ID, false, "")
	}
}

// Rules returns the default rules, the rules for all repos, and the rules
// of the repo, with the open connections of the repo on each rule. For
// AllRepos, it returns the default rules and the rules for all repos.
func (m *Manager) Rules(repo string) []Rule {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := slices.Clone(m.defaults)
	owners := []string{AllRepos, repo}
	if repo == AllRepos {
		owners = owners[:1]
	}
	for _, owner := range owners {
		var own []Rule
		for _, r := range m.rules {
			if r.Repo == owner {
				own = append(own, r)
			}
		}
		slices.SortFunc(own, func(a, b Rule) int { return cmp.Or(cmp.Compare(a.Host, b.Host), cmp.Compare(a.Port, b.Port)) })
		out = append(out, own...)
	}
	for i := range out {
		for t := range m.tunnels[out[i].ID] {
			if repo == AllRepos || t.repo == repo {
				out[i].Open++
			}
		}
	}
	return out
}

// Extend gives a rule of the repo a new lifetime, counted from now. A
// default rule has no end and cannot change here.
func (m *Manager) Extend(repo, id, lifetime string) (Rule, error) {
	m.mu.Lock()
	r, ok := m.rules[id]
	if !ok || r.Repo != repo {
		m.mu.Unlock()
		return Rule{}, ErrNoRule
	}
	until, untilStop, err := ParseLifetime(lifetime, time.Now())
	if err != nil {
		m.mu.Unlock()
		return Rule{}, err
	}
	if repo == AllRepos && untilStop {
		m.mu.Unlock()
		return Rule{}, errAllStop
	}
	old := r
	r.Until, r.UntilStop = until, untilStop
	m.rules[id] = r
	if err := m.saveLocked(); err != nil {
		m.rules[id] = old
		m.mu.Unlock()
		return Rule{}, err
	}
	m.scheduleLocked()
	m.mu.Unlock()
	m.opt.Audit("user", "egress.extend", repo, ruleDetail(r), nil)
	m.notify()
	return r, nil
}

// Allow adds a rule for the repo.
func (m *Manager) Allow(repo, target, lifetime string, private bool) (Rule, error) {
	host, port, err := ParseTarget(target)
	if err != nil {
		return Rule{}, err
	}
	m.mu.Lock()
	r, err := m.addLocked(repo, host, port, lifetime, private, "user")
	m.mu.Unlock()
	if err != nil {
		return Rule{}, err
	}
	m.opt.Audit("user", "egress.allow", repo, ruleDetail(r), nil)
	m.notify()
	return r, nil
}

func (m *Manager) addLocked(repo, host string, port int, lifetime string, private bool, source string) (Rule, error) {
	now := time.Now()
	until, untilStop, err := ParseLifetime(lifetime, now)
	if err != nil {
		return Rule{}, err
	}
	if repo == AllRepos && untilStop {
		return Rule{}, errAllStop
	}
	r := Rule{
		ID: newID(), Repo: repo, Host: host, Port: port, Private: private,
		Until: until, UntilStop: untilStop, Created: now.UTC().Truncate(time.Second), Source: source,
	}
	m.rules[r.ID] = r
	if err := m.saveLocked(); err != nil {
		delete(m.rules, r.ID)
		return Rule{}, err
	}
	m.scheduleLocked()
	return r, nil
}

// Revoke removes a rule of the repo and closes its tunnels.
func (m *Manager) Revoke(repo, id string) error {
	m.mu.Lock()
	r, ok := m.rules[id]
	m.mu.Unlock()
	if !ok || r.Repo != repo {
		return ErrNoRule
	}
	m.removeWhere("user", "egress.revoke", func(x Rule) bool { return x.ID == id })
	return nil
}

// Requests returns the requests that wait for an answer, the oldest first.
func (m *Manager) Requests() []Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Request, 0, len(m.pending))
	for _, r := range m.pending {
		out = append(out, Request{ID: r.ID, Repo: r.Repo, Host: r.Host, Port: r.Port, First: r.First, Deadline: r.Deadline, Count: r.Count})
	}
	slices.SortFunc(out, func(a, b Request) int { return a.First.Compare(b.First) })
	return out
}

// Answer answers a request. If allow is true, it adds a rule for the exact
// host and port with the lifetime, and the waiting connections continue.
func (m *Manager) Answer(id string, allow bool, lifetime string) (*Rule, error) {
	m.mu.Lock()
	req, ok := m.pending[id]
	if !ok {
		m.mu.Unlock()
		return nil, ErrNoRequest
	}
	var rule *Rule
	if allow {
		r, err := m.addLocked(req.Repo, req.Host, req.Port, lifetime, false, "request")
		if err != nil {
			m.mu.Unlock()
			return nil, err
		}
		rule = &r
		req.allowed = true
	} else {
		m.denied[key(req.Repo, req.Host, req.Port)] = time.Now().Add(denyMemory)
		req.reason = "refused by the user"
	}
	req.timer.Stop()
	delete(m.pending, id)
	close(req.done)
	m.mu.Unlock()

	detail := map[string]any{"request": id, "host": req.Host, "port": req.Port, "allowed": allow}
	if rule != nil {
		for k, v := range ruleDetail(*rule) {
			detail[k] = v
		}
	}
	m.opt.Audit("user", "egress.answer", req.Repo, detail, nil)
	m.notify()
	return rule, nil
}

// errAllStop refuses the lifetime "stop" for a rule of all repos: it has no
// container whose stop ends it.
var errAllStop = fmt.Errorf("%w: a rule for all repos takes 5m, 15m, 1h, or permanent, not stop", ErrBadInput)

// AnswerAll allows a request with a rule for all repos (ADR-027). The
// waiting requests of other repos that the rule covers continue too.
func (m *Manager) AnswerAll(id, lifetime string) (*Rule, error) {
	m.mu.Lock()
	req, ok := m.pending[id]
	if !ok {
		m.mu.Unlock()
		return nil, ErrNoRequest
	}
	r, err := m.addLocked(AllRepos, req.Host, req.Port, lifetime, false, "request")
	if err != nil {
		m.mu.Unlock()
		return nil, err
	}
	var done []*Request
	for pid, p := range m.pending {
		if r.Matches(p.Host, p.Port) {
			p.allowed = true
			p.timer.Stop()
			delete(m.pending, pid)
			close(p.done)
			done = append(done, p)
		}
	}
	m.mu.Unlock()
	for _, p := range done {
		detail := map[string]any{"request": p.ID, "host": p.Host, "port": p.Port, "allowed": true, "all_repos": true}
		for k, v := range ruleDetail(r) {
			detail[k] = v
		}
		m.opt.Audit("user", "egress.answer", p.Repo, detail, nil)
	}
	m.notify()
	return &r, nil
}

// Share turns a rule of the repo into a rule for all repos, with the same
// end (ADR-027). A rule that ends at the stop of the container cannot.
func (m *Manager) Share(repo, id string) (Rule, error) {
	m.mu.Lock()
	r, ok := m.rules[id]
	if !ok || r.Repo != repo || repo == AllRepos {
		m.mu.Unlock()
		return Rule{}, ErrNoRule
	}
	if r.UntilStop {
		m.mu.Unlock()
		return Rule{}, errAllStop
	}
	old := r
	r.Repo = AllRepos
	m.rules[id] = r
	if err := m.saveLocked(); err != nil {
		m.rules[id] = old
		m.mu.Unlock()
		return Rule{}, err
	}
	m.mu.Unlock()
	d := ruleDetail(r)
	d["from"] = repo
	m.opt.Audit("user", "egress.share", AllRepos, d, nil)
	m.notify()
	return r, nil
}

func key(repo, host string, port int) string { return repo + "|" + host + "|" + strconv.Itoa(port) }

// findLocked returns the rule in force for the repo, host, and port: a rule
// of the repo first, then a rule for all repos, then a default rule.
func (m *Manager) findLocked(repo, host string, port int) (Rule, bool) {
	now := time.Now()
	for _, owner := range []string{repo, AllRepos} {
		for _, r := range m.rules {
			if r.Repo == owner && r.Active(now) && r.Matches(host, port) {
				return r, true
			}
		}
	}
	for _, r := range m.defaults {
		if r.Matches(host, port) {
			return r, true
		}
	}
	return Rule{}, false
}

// refusal is a decision against a connection, as opposed to a failure.
type refusal struct{ reason string }

func (r refusal) Error() string { return r.reason }

// decide returns the rule for a connection. Without a rule, it asks the
// user and waits for the answer.
func (m *Manager) decide(ctx context.Context, repo, host string, port int) (Rule, error) {
	m.mu.Lock()
	if r, ok := m.findLocked(repo, host, port); ok {
		m.mu.Unlock()
		return r, nil
	}
	k := key(repo, host, port)
	if until, ok := m.denied[k]; ok {
		if time.Now().Before(until) {
			m.mu.Unlock()
			return Rule{}, refusal{"refused by the user"}
		}
		delete(m.denied, k)
	}
	var req *Request
	for _, p := range m.pending {
		if key(p.Repo, p.Host, p.Port) == k {
			req = p
		}
	}
	isNew := req == nil
	if isNew {
		now := time.Now().UTC()
		req = &Request{
			ID: newID(), Repo: repo, Host: host, Port: port, First: now,
			Deadline: now.Add(m.opt.AskTimeout), done: make(chan struct{}),
		}
		id := req.ID
		req.timer = time.AfterFunc(m.opt.AskTimeout, func() { m.timeout(id) })
		m.pending[req.ID] = req
	}
	req.Count++
	m.mu.Unlock()
	if isNew {
		m.opt.Log.Info("egress request waits for an answer", "repo", repo, "host", host, "port", port, "request", req.ID)
		m.notify()
	}

	select {
	case <-req.done:
	case <-ctx.Done():
		return Rule{}, refusal{"no answer"}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !req.allowed {
		return Rule{}, refusal{req.reason}
	}
	if r, ok := m.findLocked(repo, host, port); ok {
		return r, nil
	}
	return Rule{}, refusal{"the rule ended"}
}

func (m *Manager) timeout(id string) {
	m.mu.Lock()
	req, ok := m.pending[id]
	if ok {
		delete(m.pending, id)
		req.reason = fmt.Sprintf("no answer in %s", m.opt.AskTimeout)
		close(req.done)
	}
	m.mu.Unlock()
	if ok {
		m.notify()
	}
}

// Log returns the last connections of the repo, the newest last.
func (m *Manager) Log(repo string) []LogEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.logs[repo])
}

func (m *Manager) logConn(repo string, e LogEntry) {
	e.Time = time.Now().UTC()
	m.mu.Lock()
	l := append(m.logs[repo], e)
	if len(l) > logSize {
		l = slices.Clone(l[len(l)-logSize:])
	}
	m.logs[repo] = l
	m.mu.Unlock()
	m.notify()
}

// hostAddrs returns the addresses of all interfaces of the host.
func hostAddrs() []netip.Addr {
	ifaddrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, a := range ifaddrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			out = append(out, p.Addr())
		}
	}
	return out
}
