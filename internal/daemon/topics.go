package daemon

import (
	"context"
	"errors"
	"strings"

	"github.com/scuq/jad/internal/proto"
	"github.com/scuq/jad/internal/registry"
)

// The topics of the event socket. A topic that ends in /ID belongs to one
// repo.
const (
	TopicRepos          = "repos"
	TopicEgressRequests = "egress.requests"
	TopicEgressRules    = "egress.rules" // + "/" + repo ID
	TopicEgressLog      = "egress.log"   // + "/" + repo ID
	TopicSessions       = "sessions"     // + "/" + repo ID
	TopicSecrets        = "secrets"
	TopicSecretGrants   = "secrets.grants" // + "/" + repo ID
	TopicSecretRequests = "secrets.requests"
	TopicFiles          = "files" // + "/" + repo ID
	TopicLogins         = "logins"
	TopicLoginRuns      = "logins.runs"
)

// ErrBadTopic reports a topic that the daemon does not know.
var ErrBadTopic = errors.New("unknown topic")

// changed tells the event socket that the topics below prefix changed.
func (d *Daemon) changed(prefix string) {
	if d.opt.OnChange != nil {
		d.opt.OnChange(prefix)
	}
}

// Snapshot returns the state of a topic.
func (d *Daemon) Snapshot(ctx context.Context, topic string) (any, error) {
	switch topic {
	case TopicRepos:
		return d.Status(ctx)
	case TopicEgressRequests:
		return d.egress.Requests(), nil
	case TopicSecrets:
		return d.secrets.List(), nil
	case TopicSecretRequests:
		return d.secrets.Requests(), nil
	case TopicLogins:
		return d.DefaultLogins(), nil
	case TopicLoginRuns:
		return d.LoginRuns(), nil
	}
	kind, id, ok := strings.Cut(topic, "/")
	if !ok {
		return nil, ErrBadTopic
	}
	if _, ok := d.reg.Get(id); !ok {
		return nil, registry.ErrNotFound
	}
	switch kind {
	case TopicSessions:
		list, err := d.Sessions(ctx, id)
		if errors.Is(err, ErrNoGuest) {
			return []proto.SessionInfo{}, nil
		}
		return list, err
	case TopicEgressRules:
		return d.egress.Rules(id), nil
	case TopicEgressLog:
		return d.egress.Log(id), nil
	case TopicSecretGrants:
		return d.secrets.Grants(id), nil
	case TopicFiles:
		return d.fileChanges(id), nil
	case TopicFolders:
		return d.folders.Grants(id), nil
	case TopicPorts:
		return d.Ports(ctx, id)
	}
	return nil, ErrBadTopic
}
