package daemon

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/scuq/jad/internal/guestclient"
	"github.com/scuq/jad/internal/proto"
)

// A login run is a terminal session in a repo container that runs the login
// of an agent: claude setup-token, or codex login --device-auth. At its end
// the daemon reads the login from the output and stores it as the login for
// all repos.
//
// The run uses the programs below /usr/local/bin, which belong to root in
// the image, a PATH of system directories, and an empty home directory, so
// no file of the agents in the home volume takes part. A process of the
// container can still write into the terminal of the run: the user starts
// a run only in a repo that they trust.

// loginPath is the PATH of a login run.
const loginPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// loginCols is the terminal width of a login run. Claude Code breaks a long
// line at the width of the terminal, and the sign-in link and the token
// must each stay on one line. The browser cannot change it, so the page
// shows the link and the code of a run outside the terminal.
const loginCols = 1000

// loginWatch is how long the daemon looks for the sign-in link of a run.
// The device code of Codex ends after 15 minutes.
const loginWatch = 30 * time.Minute

// loginHosts are the hosts of the sign-in pages, by agent. The page shows a
// link only to these, so a process in the container cannot put a link to
// another site there.
var loginHosts = map[string][]string{
	"claude": {"claude.ai", "claude.com", "platform.claude.com", "console.anthropic.com"},
	"codex":  {"auth.openai.com"},
}

// The markers around the Codex login file in the output of a run.
const (
	codexBegin = "@@jad-codex-login@@"
	codexEnd   = "@@jad-codex-end@@"
)

// loginScripts are the shell scripts of the login runs, by agent.
var loginScripts = map[string]string{
	"claude": `d=$(mktemp -d) && trap 'rm -rf "$d"' EXIT && ` +
		`printf '{"hasCompletedOnboarding": true}\n' > "$d/.claude.json" && ` +
		`HOME="$d" /usr/local/bin/claude setup-token`,
	"codex": `d=$(mktemp -d) && trap 'rm -rf "$d"' EXIT && ` +
		`HOME="$d" CODEX_HOME="$d" /usr/local/bin/codex login --device-auth && ` +
		`printf '\n%s' '` + codexBegin + `' && base64 -w0 "$d/auth.json" && printf '%s\n' '` + codexEnd + `'`,
}

// LoginRun is the state of the last login run of an agent.
type LoginRun struct {
	State   string    `json:"state"` // running, done, or failed
	Repo    string    `json:"repo"`
	Session uint32    `json:"session"`
	URL     string    `json:"url,omitempty"`  // the sign-in page, while the run runs
	Code    string    `json:"code,omitempty"` // the code to type on that page (Codex)
	Error   string    `json:"error,omitempty"`
	At      time.Time `json:"at"`
}

// LoginRuns returns the last login run of each agent.
func (d *Daemon) LoginRuns() map[string]LoginRun {
	d.loginMu.Lock()
	defer d.loginMu.Unlock()
	return maps.Clone(d.runs)
}

func (d *Daemon) setRun(agent string, r LoginRun) {
	r.At = time.Now().UTC()
	d.loginMu.Lock()
	d.runs[agent] = r
	d.loginMu.Unlock()
	d.changed(TopicLoginRuns)
}

// loginRunOf returns the agent of a login run, if the session is one.
func (d *Daemon) loginRunOf(repo string, id uint32) (string, bool) {
	d.loginMu.Lock()
	defer d.loginMu.Unlock()
	a, ok := d.runKeys[termKey{repo, id}]
	return a, ok
}

// loginStarting reports whether StartLoginRun starts a run in the repo now.
func (d *Daemon) loginStarting(repo string) bool {
	d.loginMu.Lock()
	defer d.loginMu.Unlock()
	return d.starting[repo] > 0
}

// takeRun removes the session from the login runs that run and returns
// its agent. Only the first caller gets ok, so a run ends one time.
func (d *Daemon) takeRun(repo string, id uint32) (string, bool) {
	d.loginMu.Lock()
	defer d.loginMu.Unlock()
	a, ok := d.runKeys[termKey{repo, id}]
	delete(d.runKeys, termKey{repo, id})
	return a, ok
}

// StartLoginRun starts the login of the agent in the container of the repo.
func (d *Daemon) StartLoginRun(ctx context.Context, id, agent string) (proto.SessionInfo, error) {
	script, ok := loginScripts[agent]
	if !ok {
		return proto.SessionInfo{}, fmt.Errorf("%w: agent %q (use claude or codex)", ErrBadLogin, agent)
	}
	if r, ok := d.reg.Get(id); ok && r.Host {
		return proto.SessionInfo{}, fmt.Errorf("%w: log in to %s in a shell of the host", ErrHostRepo, agent)
	}
	c, err := d.guest(id)
	if err != nil {
		return proto.SessionInfo{}, err
	}
	d.loginMu.Lock()
	d.starting[id]++
	d.loginMu.Unlock()
	defer func() {
		d.loginMu.Lock()
		if d.starting[id]--; d.starting[id] <= 0 {
			delete(d.starting, id)
		}
		d.loginMu.Unlock()
	}()
	var info proto.SessionInfo
	err = c.Call(ctx, proto.MSessionStart, proto.SessionStart{
		Name: agent + " login", Kind: "login-" + agent, Argv: []string{"/bin/sh", "-c", script},
		Env: []string{"PATH=" + loginPath}, Dir: "/tmp", Cols: loginCols, Rows: 30,
	}, &info)
	d.record("user", "login.run", id, map[string]any{"agent": agent, "session": info.ID}, err)
	if err != nil {
		return info, err
	}
	d.term(id, info.ID, true)
	d.loginMu.Lock()
	d.runKeys[termKey{id, info.ID}] = agent
	d.loginMu.Unlock()
	d.setRun(agent, LoginRun{State: "running", Repo: id, Session: info.ID})
	d.changed(TopicSessions + "/" + id)
	go d.watchRun(id, info.ID, agent)
	// The exit event of a run that ended at once came before the line
	// above, so ask the guest.
	var list []proto.SessionInfo
	if c.Call(ctx, proto.MSessionList, nil, &list) == nil {
		for _, s := range list {
			if s.ID == info.ID && !s.Running {
				if _, ok := d.takeRun(id, info.ID); ok {
					go d.finishLoginRun(id, info.ID, agent, s.ExitCode)
				}
			}
		}
	}
	return info, nil
}

// finishLoginRun reads the login from the output of an ended run. On
// success it stores the login and removes the session, so neither the
// daemon nor the guest keeps the output. On failure the session stays, so
// the user can read why.
// watchRun shows the sign-in link and the code of a run as soon as the
// output has them.
func (d *Daemon) watchRun(repo string, id uint32, agent string) {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	end := time.After(loginWatch)
	for {
		select {
		case <-d.stop:
			return
		case <-end:
			return
		case <-t.C:
		}
		if _, ok := d.loginRunOf(repo, id); !ok {
			return
		}
		b := d.term(repo, id, false)
		if b == nil {
			continue
		}
		b.mu.Lock()
		out := bytes.Clone(b.ring)
		b.mu.Unlock()
		link, code := loginPrompt(agent, out)
		clear(out)
		d.loginMu.Lock()
		run := d.runs[agent]
		d.loginMu.Unlock()
		if run.State != "running" || run.Session != id || (run.URL == link && run.Code == code) {
			continue
		}
		run.URL, run.Code = link, code
		d.setRun(agent, run)
	}
}

// runningRun returns the run of the agent that runs now.
func (d *Daemon) runningRun(agent string) (LoginRun, error) {
	d.loginMu.Lock()
	run, ok := d.runs[agent]
	_, live := d.runKeys[termKey{run.Repo, run.Session}]
	d.loginMu.Unlock()
	if !ok || run.State != "running" || !live {
		return LoginRun{}, fmt.Errorf("%w: no login of %s runs", ErrBadLogin, agent)
	}
	return run, nil
}

// SendLoginCode types the code of the sign-in page into the run of the
// agent, with Enter.
func (d *Daemon) SendLoginCode(agent string, code []byte) error {
	code = bytes.TrimSpace(code)
	if len(code) == 0 || len(code) > 1024 || bytes.ContainsAny(code, "\r\n\x00\x1b") {
		return fmt.Errorf("%w: the code is one line of at most 1024 characters", ErrBadLogin)
	}
	run, err := d.runningRun(agent)
	if err != nil {
		return err
	}
	in := append(bytes.Clone(code), '\r')
	defer clear(in)
	return d.Input(run.Repo, run.Session, in)
}

// CancelLoginRun ends the run of the agent.
func (d *Daemon) CancelLoginRun(ctx context.Context, agent string) error {
	run, err := d.runningRun(agent)
	if err != nil {
		return err
	}
	c, err := d.guest(run.Repo)
	if err != nil {
		return err
	}
	d.loginMu.Lock()
	d.cancelled[termKey{run.Repo, run.Session}] = true
	d.loginMu.Unlock()
	d.record("user", "login.run.cancel", run.Repo, map[string]any{"agent": agent, "session": run.Session}, nil)
	return c.Call(ctx, proto.MSessionSignal, proto.SessionSignal{ID: run.Session, Signal: int(syscall.SIGTERM)}, nil)
}

// The caller took the run with takeRun.
func (d *Daemon) finishLoginRun(repo string, id uint32, agent string, code int) {
	run := LoginRun{Repo: repo, Session: id}
	d.loginMu.Lock()
	cancelled := d.cancelled[termKey{repo, id}]
	delete(d.cancelled, termKey{repo, id})
	d.loginMu.Unlock()
	var out []byte
	if b := d.term(repo, id, false); b != nil {
		b.mu.Lock()
		out = bytes.Clone(b.ring)
		b.mu.Unlock()
	}
	defer clear(out)
	value, kind := loginFromOutput(agent, out)
	defer clear(value)
	switch {
	case cancelled:
		run.State, run.Error = "failed", "you cancelled the login"
	case value == nil:
		run.State, run.Error = "failed", fmt.Sprintf("the output has no login (exit code %d): read the terminal of the run", code)
	default:
		if err := d.SetupLogin(agent, kind, value); err != nil {
			run.State, run.Error = "failed", err.Error()
		} else {
			run.State = "done"
		}
	}
	d.record("guest", "login.run.end", repo, map[string]any{"agent": agent, "session": id, "state": run.State}, nil)
	if run.State == "done" || cancelled {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		d.removeSession(ctx, repo, id)
	}
	d.setRun(agent, run)
}

// endStrayRuns ends the login runs of a guest that the daemon does not
// track, after a restart of the daemon: their output can hold a login, and
// nobody waits for them. A run that still runs gets SIGTERM, and its exit
// removes it.
func (d *Daemon) endStrayRuns(ctx context.Context, repo string, c *guestclient.Client, list []proto.SessionInfo) {
	for _, s := range list {
		if !strings.HasPrefix(s.Kind, "login-") {
			continue
		}
		if _, ok := d.loginRunOf(repo, s.ID); ok {
			continue
		}
		if s.Running {
			_ = c.Call(ctx, proto.MSessionSignal, proto.SessionSignal{ID: s.ID, Signal: int(syscall.SIGTERM)}, nil)
		} else {
			d.removeSession(ctx, repo, s.ID)
		}
	}
}

// removeSession drops an ended session in the guest and its buffer.
func (d *Daemon) removeSession(ctx context.Context, repo string, id uint32) {
	if c, err := d.guest(repo); err == nil {
		_ = c.Call(ctx, proto.MSessionRemove, proto.SessionRef{ID: id}, nil)
	}
	d.tmu.Lock()
	if b := d.terms[termKey{repo, id}]; b != nil {
		b.mu.Lock()
		clear(b.ring)
		b.mu.Unlock()
		delete(d.terms, termKey{repo, id})
	}
	d.tmu.Unlock()
	d.changed(TopicSessions + "/" + repo)
}

var (
	ansiSeq     = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[@-Z\\-_]`)
	claudeToken = regexp.MustCompile(`sk-ant-oat[0-9]{2}-[A-Za-z0-9_-]{20,}`)
)

var (
	httpsLink  = regexp.MustCompile(`https://[^\s"'<>\x00-\x1f\x7f]+`)
	deviceCode = regexp.MustCompile(`\b[A-Z0-9]{4}-[A-Z0-9]{4,6}\b`)
)

// loginPrompt returns the last sign-in link in the output of a run, and
// for Codex the last device code. A link to a host outside loginHosts does
// not count.
func loginPrompt(agent string, out []byte) (string, string) {
	plain := ansiSeq.ReplaceAll(out, nil)
	defer clear(plain)
	link := ""
	for _, m := range httpsLink.FindAll(plain, -1) {
		u, err := url.Parse(strings.TrimRight(string(m), ".,;:)]}"))
		if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" ||
			!slices.Contains(loginHosts[agent], u.Hostname()) {
			continue
		}
		link = u.String()
	}
	code := ""
	if agent == "codex" {
		if all := deviceCode.FindAll(plain, -1); len(all) > 0 {
			code = string(all[len(all)-1])
		}
	}
	return link, code
}

// loginFromOutput returns the login in the output of a run and its kind,
// or nil. The last match counts, because a run prints its result last.
func loginFromOutput(agent string, out []byte) ([]byte, string) {
	plain := ansiSeq.ReplaceAll(out, nil)
	defer clear(plain)
	switch agent {
	case "claude":
		all := claudeToken.FindAll(plain, -1)
		if len(all) == 0 {
			return nil, ""
		}
		return bytes.Clone(all[len(all)-1]), "claude-token"
	case "codex":
		i := bytes.LastIndex(plain, []byte(codexBegin))
		if i < 0 {
			return nil, ""
		}
		rest := plain[i+len(codexBegin):]
		j := bytes.Index(rest, []byte(codexEnd))
		if j < 0 {
			return nil, ""
		}
		enc := bytes.Join(bytes.Fields(rest[:j]), nil)
		v := make([]byte, base64.StdEncoding.DecodedLen(len(enc)))
		n, err := base64.StdEncoding.Decode(v, enc)
		if err != nil {
			return nil, ""
		}
		return v[:n], "codex-chatgpt"
	}
	return nil, ""
}
