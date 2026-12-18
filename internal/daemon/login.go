package daemon

import (
	"errors"
	"fmt"
	"slices"

	"github.com/scuq/aditor/internal/registry"
	"github.com/scuq/aditor/internal/secret"
)

// LoginKind is one way to give an agent its login.
type LoginKind struct {
	Agent string `json:"agent"` // the session kind that gets the login
	Env   string `json:"env"`   // the environment variable with the value
}

// LoginKinds are the logins that the daemon can put into a session, by
// kind.
var LoginKinds = map[string]LoginKind{
	"claude-token":  {Agent: "claude", Env: "CLAUDE_CODE_OAUTH_TOKEN"}, // from claude setup-token
	"anthropic-key": {Agent: "claude", Env: "ANTHROPIC_API_KEY"},
	"openai-key":    {Agent: "codex", Env: "OPENAI_API_KEY"},
}

// Errors of the logins.
var (
	ErrBadLogin = errors.New("login is not valid")
	ErrNoLogin  = errors.New("the login of the agent is not usable")
)

// SetLogin sets the login of an agent of a repo to the secret name, or
// removes it if kind and name are empty. The secret must be in the store.
func (d *Daemon) SetLogin(id, agent, kind, name string) (registry.Repo, error) {
	var l *registry.Login
	if kind != "" || name != "" {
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
				return registry.Repo{}, fmt.Errorf("%w: agent %q (use claude or codex)", ErrBadLogin, agent)
			}
			return registry.Repo{}, fmt.Errorf("%w: kind %q for %s (use %v)", ErrBadLogin, kind, agent, kinds)
		}
		if err := secret.ValidName(name); err != nil {
			return registry.Repo{}, err
		}
		if !slices.ContainsFunc(d.secrets.List(), func(s secret.Secret) bool { return s.Name == name }) {
			return registry.Repo{}, fmt.Errorf("%w: %q", secret.ErrNoSecret, name)
		}
		l = &registry.Login{Kind: kind, Secret: name}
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

// loginEnv returns the environment entry with the login of the agent for
// the repo, and the name of its secret. A repo without a login for the
// agent gets none, and the agent asks for a login in its own home volume.
func (d *Daemon) loginEnv(r registry.Repo, agent string) ([]string, string, error) {
	l, ok := r.Logins[agent]
	if !ok {
		return nil, "", nil
	}
	k, ok := LoginKinds[l.Kind]
	if !ok || k.Agent != agent {
		return nil, "", fmt.Errorf("%w: the %s login of this repo has the kind %q", ErrNoLogin, agent, l.Kind)
	}
	v, err := d.secrets.Value(l.Secret)
	if err != nil {
		return nil, "", fmt.Errorf("%w: the %s login of this repo names the secret %q: %w", ErrNoLogin, agent, l.Secret, err)
	}
	e := k.Env + "=" + string(v)
	clear(v)
	return []string{e}, l.Secret, nil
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
