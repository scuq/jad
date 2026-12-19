package daemon

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/scuq/jad/internal/fsutil"
	"github.com/scuq/jad/internal/guestclient"
	"github.com/scuq/jad/internal/proto"
	"github.com/scuq/jad/internal/registry"
	"github.com/scuq/jad/internal/secret"
)

// LoginKind is one way to give an agent its login: a variable in the
// environment of the session, or a file in the home directory of the
// container.
type LoginKind struct {
	Agent string `json:"agent"`          // the session kind that gets the login
	Env   string `json:"env,omitempty"`  // the environment variable with the value
	File  string `json:"file,omitempty"` // the file with the value, below the home directory
}

// codexAuthFile is the login file of Codex. Codex changes it when it
// refreshes the login.
const codexAuthFile = ".codex/auth.json"

// LoginKinds are the logins that the daemon can give a session, by kind.
var LoginKinds = map[string]LoginKind{
	"claude-token":  {Agent: "claude", Env: "CLAUDE_CODE_OAUTH_TOKEN"}, // from claude setup-token
	"anthropic-key": {Agent: "claude", Env: "ANTHROPIC_API_KEY"},
	"openai-key":    {Agent: "codex", Env: "OPENAI_API_KEY"},
	"codex-chatgpt": {Agent: "codex", File: codexAuthFile}, // from codex login
}

// claudeState marks the first start of Claude Code as done. Without it,
// Claude Code asks for a login although CLAUDE_CODE_OAUTH_TOKEN is set.
const claudeState = ".claude.json"

// loginSyncEvery is the interval of the copy of newer Codex logins from the
// containers to the store. Codex refreshes its login some days apart.
const loginSyncEvery = 5 * time.Minute

// Errors of the logins.
var (
	ErrBadLogin     = errors.New("login is not valid")
	ErrNoLogin      = errors.New("the login of the agent is not usable")
	ErrLoginAccount = errors.New("the login file names another account")
)

// checkLogin returns the login of kind and name for agent, or nil if both
// are empty. The secret must be in the store.
func (d *Daemon) checkLogin(agent, kind, name string) (*registry.Login, error) {
	if kind == "" && name == "" {
		return nil, nil
	}
	k, ok := LoginKinds[kind]
	if !ok || k.Agent != agent {
		var kinds []string
		for n, k := range LoginKinds {
			if k.Agent == agent {
				kinds = append(kinds, n)
			}
		}
		slices.Sort(kinds)
		if len(kinds) == 0 {
			return nil, fmt.Errorf("%w: agent %q (use claude or codex)", ErrBadLogin, agent)
		}
		return nil, fmt.Errorf("%w: kind %q for %s (use %v)", ErrBadLogin, kind, agent, kinds)
	}
	if err := secret.ValidName(name); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(d.secrets.List(), func(s secret.Secret) bool { return s.Name == name }) {
		return nil, fmt.Errorf("%w: %q", secret.ErrNoSecret, name)
	}
	return &registry.Login{Kind: kind, Secret: name}, nil
}

// SetLogin sets the own login of an agent of a repo to the secret name, or
// removes it if kind and name are empty. The secret must be in the store.
func (d *Daemon) SetLogin(id, agent, kind, name string) (registry.Repo, error) {
	l, err := d.checkLogin(agent, kind, name)
	if err != nil {
		return registry.Repo{}, err
	}
	r, err := d.reg.SetLogin(id, agent, l)
	detail := map[string]any{"agent": agent}
	if l != nil {
		detail["kind"], detail["secret"] = l.Kind, l.Secret
	}
	d.record("user", "repo.login", id, detail, err)
	if err == nil {
		d.changed(TopicRepos)
	}
	return r, err
}

// loadLogins reads the logins for all repos. A missing file means none.
func (d *Daemon) loadLogins() error {
	d.logins = map[string]registry.Login{}
	b, err := os.ReadFile(d.opt.Paths.Logins())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &d.logins); err != nil {
		return fmt.Errorf("%s: %w", d.opt.Paths.Logins(), err)
	}
	return nil
}

// DefaultLogins returns the logins for all repos, by agent.
func (d *Daemon) DefaultLogins() map[string]registry.Login {
	d.loginMu.Lock()
	defer d.loginMu.Unlock()
	return maps.Clone(d.logins)
}

// SetDefaultLogin sets the login of an agent for all repos without an own
// login, or removes it if kind and name are empty.
func (d *Daemon) SetDefaultLogin(agent, kind, name string) error {
	if _, ok := sessionArgv[agent]; !ok || agent == "shell" {
		return fmt.Errorf("%w: agent %q (use claude or codex)", ErrBadLogin, agent)
	}
	l, err := d.checkLogin(agent, kind, name)
	if err != nil {
		return err
	}
	d.loginMu.Lock()
	next := maps.Clone(d.logins)
	if l == nil {
		delete(next, agent)
	} else {
		next[agent] = *l
	}
	b, _ := json.MarshalIndent(next, "", "  ")
	err = fsutil.WriteAtomic(d.opt.Paths.Logins(), append(b, '\n'), 0o600)
	if err == nil {
		d.logins = next
	}
	d.loginMu.Unlock()
	detail := map[string]any{"agent": agent}
	if l != nil {
		detail["kind"], detail["secret"] = l.Kind, l.Secret
	}
	d.record("user", "login.default", "", detail, err)
	if err == nil {
		d.changed(TopicLogins)
		d.changed(TopicRepos)
	}
	return err
}

// SetupLogin stores value as the secret login-AGENT and makes it the login
// of the agent for all repos.
func (d *Daemon) SetupLogin(agent, kind string, value []byte) error {
	k, ok := LoginKinds[kind]
	if !ok || k.Agent != agent {
		_, err := d.checkLogin(agent, kind, "x")
		return err
	}
	value = bytes.TrimSpace(value)
	if len(value) == 0 {
		return fmt.Errorf("%w: the value is empty", ErrBadLogin)
	}
	if k.File == codexAuthFile {
		if _, err := parseCodexAuth(value); err != nil {
			return err
		}
	} else if bytes.ContainsAny(value, "\n\r\x00") {
		return fmt.Errorf("%w: a token or a key is one line", ErrBadLogin)
	}
	name := "login-" + agent
	if err := d.secrets.Set(name, value); err != nil {
		return err
	}
	return d.SetDefaultLogin(agent, kind, name)
}

// ImportCodexLogin takes the Codex login of the host user, from
// $CODEX_HOME/auth.json or ~/.codex/auth.json, as the Codex login for all
// repos.
func (d *Daemon) ImportCodexLogin() error {
	dir := os.Getenv("CODEX_HOME")
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(d.opt.Paths.Home, ".codex")
	}
	f, err := os.Open(filepath.Join(dir, "auth.json"))
	if err != nil {
		return fmt.Errorf("%w: no Codex login on the host (run codex login): %v", ErrBadLogin, err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, secret.MaxValue+1))
	if err != nil {
		return err
	}
	defer clear(b)
	return d.SetupLogin("codex", "codex-chatgpt", b)
}

// loginOf returns the login of the agent for the repo: its own login, else
// the login for all repos.
func (d *Daemon) loginOf(r registry.Repo, agent string) (registry.Login, string, bool) {
	if r.Host {
		return registry.Login{}, "", false // the agents use the own logins of the host (ADR-014)
	}
	if l, ok := r.Logins[agent]; ok {
		return l, "of this repo", true
	}
	d.loginMu.Lock()
	defer d.loginMu.Unlock()
	l, ok := d.logins[agent]
	return l, "for all repos", ok
}

// prepareLogin gives the session of the agent its login. It returns the
// environment entries for the session and the name of the secret. A repo
// with no login for the agent gets none, and the agent asks for a login in
// its own home volume.
func (d *Daemon) prepareLogin(ctx context.Context, c *guestclient.Client, r registry.Repo, agent string) ([]string, string, error) {
	l, where, ok := d.loginOf(r, agent)
	if !ok {
		return nil, "", nil
	}
	k, ok := LoginKinds[l.Kind]
	if !ok || k.Agent != agent {
		return nil, "", fmt.Errorf("%w: the %s login %s has the kind %q", ErrNoLogin, agent, where, l.Kind)
	}
	if k.File != "" {
		d.syncMu.Lock()
		defer d.syncMu.Unlock()
		// The container can hold a newer login than the store, if Codex
		// refreshed it after the last copy. Take it first, so the write
		// below does not put back a login that the refresh made invalid.
		d.pullLoginLocked(ctx, c, r.ID, l)
	}
	v, err := d.secrets.Value(l.Secret)
	if err != nil {
		return nil, "", fmt.Errorf("%w: the %s login %s names the secret %q: %w", ErrNoLogin, agent, where, l.Secret, err)
	}
	defer clear(v)
	var env []string
	if k.Env != "" {
		env = []string{k.Env + "=" + string(v)}
	} else if err := c.Call(ctx, proto.MHomeWrite, proto.HomeWrite{Path: k.File, Data: v}, nil); err != nil {
		return nil, "", fmt.Errorf("%w: the container cannot take the %s login file, restart the container: %v", ErrNoLogin, agent, err)
	}
	if agent == "claude" {
		// A container from an older build has no home.write: Claude Code
		// then shows its first-start steps, and the login still works.
		_ = c.Call(ctx, proto.MHomeWrite, proto.HomeWrite{
			Path: claudeState, Data: []byte(`{"hasCompletedOnboarding": true}` + "\n"), IfMissing: true,
		}, nil)
	}
	return env, l.Secret, nil
}

// pullLoginLocked copies the Codex login file of the container to the store
// if it is newer and names the same account. A file of another account is
// refused: an agent could else give all repos a login that it controls.
// The caller holds syncMu.
func (d *Daemon) pullLoginLocked(ctx context.Context, c *guestclient.Client, repo string, l registry.Login) {
	var got proto.HomeData
	if err := c.Call(ctx, proto.MHomeRead, proto.HomeRead{Path: codexAuthFile}, &got); err != nil || got.Missing {
		return
	}
	defer clear(got.Data)
	cur, err := d.secrets.Value(l.Secret)
	if err != nil {
		return
	}
	defer clear(cur)
	newer, err := codexNewer(cur, got.Data)
	detail := map[string]any{"agent": "codex", "secret": l.Secret}
	if err != nil {
		d.record("guest", "login.pull", repo, detail, err)
		return
	}
	if newer {
		err = d.secrets.Set(l.Secret, bytes.TrimSpace(got.Data))
		d.record("guest", "login.pull", repo, detail, err)
	}
}

// pullLogin copies a newer Codex login of the container of the repo to the
// store, if the repo uses a login file.
func (d *Daemon) pullLogin(ctx context.Context, id string) {
	r, ok := d.reg.Get(id)
	if !ok {
		return
	}
	l, _, ok := d.loginOf(r, "codex")
	if !ok || LoginKinds[l.Kind].File == "" {
		return
	}
	c, err := d.guest(id)
	if err != nil {
		return
	}
	d.syncMu.Lock()
	defer d.syncMu.Unlock()
	d.pullLoginLocked(ctx, c, id, l)
}

// loginLoop copies newer Codex logins of the running containers to the
// store until the daemon closes.
func (d *Daemon) loginLoop() {
	t := time.NewTicker(loginSyncEvery)
	defer t.Stop()
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
		}
		d.mu.Lock()
		ids := slices.Collect(maps.Keys(d.inst))
		d.mu.Unlock()
		for _, id := range ids {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			d.pullLogin(ctx, id)
			cancel()
		}
	}
}

// codexAuth is the part of the Codex login file that the daemon reads.
type codexAuth struct {
	Tokens *struct {
		IDToken      string `json:"id_token"`
		RefreshToken string `json:"refresh_token"`
		AccountID    string `json:"account_id"`
	} `json:"tokens"`
	LastRefresh time.Time `json:"last_refresh"`
}

// account returns the account of the login: account_id, else the subject
// of the ID token. The daemon does not check the signature of the token,
// so the account only tells two logins apart.
func (a codexAuth) account() string {
	if a.Tokens.AccountID != "" {
		return a.Tokens.AccountID
	}
	parts := strings.Split(a.Tokens.IDToken, ".")
	if len(parts) != 3 {
		return ""
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Sub string `json:"sub"`
	}
	if json.Unmarshal(b, &claims) != nil {
		return ""
	}
	return claims.Sub
}

// parseCodexAuth reads a Codex login file of a ChatGPT login.
func parseCodexAuth(b []byte) (codexAuth, error) {
	var a codexAuth
	if err := json.Unmarshal(b, &a); err != nil {
		return a, fmt.Errorf("%w: the Codex login file is not JSON: %v", ErrBadLogin, err)
	}
	if a.Tokens == nil || a.Tokens.RefreshToken == "" {
		return a, fmt.Errorf("%w: the Codex login file has no ChatGPT login (use openai-key for an API key)", ErrBadLogin)
	}
	if a.account() == "" {
		return a, fmt.Errorf("%w: the Codex login file names no account", ErrBadLogin)
	}
	return a, nil
}

// codexNewer reports whether the login file got is newer than the login
// file stored. It returns ErrLoginAccount if got names another account. A
// file that is not a ChatGPT login, for example after codex logout, is not
// newer.
func codexNewer(stored, got []byte) (bool, error) {
	s, err := parseCodexAuth(stored)
	if err != nil {
		return false, nil
	}
	g, err := parseCodexAuth(got)
	if err != nil {
		return false, nil
	}
	if g.account() != s.account() {
		return false, ErrLoginAccount
	}
	return g.LastRefresh.After(s.LastRefresh) && !bytes.Equal(bytes.TrimSpace(stored), bytes.TrimSpace(got)), nil
}

// ErrBadSkills reports a skills setting without on.
var ErrBadSkills = errors.New("bad skills setting")

// SetSkills turns the mount of the host skills of the repo on or off. It
// applies at the next start of the container (ADR-009).
func (d *Daemon) SetSkills(id string, on bool) (registry.Repo, error) {
	r, err := d.reg.SetSkills(id, on)
	d.record("user", "repo.skills", id, map[string]any{"on": on}, err)
	if err == nil {
		d.changed(TopicRepos)
	}
	return r, err
}

// SetChatMode sets the permission mode of the new chats of the repo. It
// applies to the next chat.
func (d *Daemon) SetChatMode(id, m string) (registry.Repo, error) {
	r, err := d.reg.SetChatMode(id, m)
	d.record("user", "repo.chatmode", id, map[string]any{"mode": m}, err)
	if err == nil {
		d.changed(TopicRepos)
	}
	return r, err
}

// SetGitMode sets the git mode of the repo. It applies at the next start of
// the container.
func (d *Daemon) SetGitMode(id string, m registry.GitMode) (registry.Repo, error) {
	r, err := d.reg.SetGitMode(id, m)
	d.record("user", "repo.gitmode", id, map[string]any{"mode": m}, err)
	if err == nil {
		d.changed(TopicRepos)
	}
	return r, err
}
