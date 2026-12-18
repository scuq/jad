package secret

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"time"

	"github.com/scuq/aditor/internal/proto"
)

const (
	// askTimeout is the wait for the answer of the user, as for egress.
	askTimeout = 30 * time.Second
	// denyMemory is how long a refusal answers the same request again, so
	// that an agent that asks in a loop does not ask the user each time.
	denyMemory = time.Minute
	// callTimeout bounds the read of a call and the write of a reply.
	callTimeout = 5 * time.Second
	maxCall     = 4096
)

// ErrNoRequest reports a request that does not wait, or has an answer.
var ErrNoRequest = errors.New("no such request, or it has an answer already")

// Request is a secret that a repo asks for. It waits for the answer of the
// user.
type Request struct {
	ID    string    `json:"id"`
	Repo  string    `json:"repo"`
	Name  string    `json:"name"`
	Known bool      `json:"known"` // the store has a secret with the name
	First time.Time `json:"first"`
	// Deadline is the end of the wait: a request with no answer by then is
	// refused.
	Deadline time.Time `json:"deadline"`
	Count    int       `json:"count"` // calls that wait for this answer

	done    chan struct{}
	timer   *time.Timer
	allowed bool
	reason  string
}

// refusal is a decision against a request, as opposed to a failure.
type refusal struct{ reason string }

func (r refusal) Error() string { return r.reason }

// Requests returns the waiting requests, the oldest first.
func (m *Manager) Requests() []Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Request, 0, len(m.pending))
	for _, r := range m.pending {
		_, known := m.secrets[r.Name]
		out = append(out, Request{ID: r.ID, Repo: r.Repo, Name: r.Name, Known: known, First: r.First, Deadline: r.Deadline, Count: r.Count})
	}
	slices.SortFunc(out, func(a, b Request) int { return a.First.Compare(b.First) })
	return out
}

// Answer answers a request. If allow is true, it grants the secret to the
// repo for the lifetime, and the waiting calls return.
func (m *Manager) Answer(id string, allow bool, life string) (*Grant, error) {
	m.mu.Lock()
	req, ok := m.pending[id]
	m.mu.Unlock()
	if !ok {
		return nil, ErrNoRequest
	}
	var grant *Grant
	if allow {
		g, err := m.Grant("user", req.Repo, req.Name, life, "request")
		if err != nil {
			return nil, err
		}
		grant = &g
	}
	m.mu.Lock()
	if _, ok := m.pending[id]; ok {
		if allow {
			req.allowed = true
		} else {
			m.denied[req.Repo+"|"+req.Name] = time.Now().Add(denyMemory)
			req.reason = "refused by the user"
		}
		req.timer.Stop()
		delete(m.pending, id)
		close(req.done)
	} else if !allow {
		m.mu.Unlock()
		return nil, ErrNoRequest
	}
	m.mu.Unlock()
	detail := map[string]any{"request": id, "name": req.Name, "allowed": allow}
	if grant != nil {
		for k, v := range grantDetail(*grant) {
			detail[k] = v
		}
	}
	m.opt.Audit("user", "secret.answer", req.Repo, detail, nil)
	m.notify()
	return grant, nil
}

// ask returns the grant in force for the repo and the secret. Without one,
// it asks the user and waits for the answer.
func (m *Manager) ask(ctx context.Context, repo, name string) (Grant, error) {
	if err := ValidName(name); err != nil {
		return Grant{}, err
	}
	m.mu.Lock()
	if g, ok := m.activeLocked(repo, name, time.Now()); ok {
		m.mu.Unlock()
		return g, nil
	}
	k := repo + "|" + name
	if until, ok := m.denied[k]; ok {
		if time.Now().Before(until) {
			m.mu.Unlock()
			return Grant{}, refusal{"refused by the user"}
		}
		delete(m.denied, k)
	}
	var req *Request
	for _, p := range m.pending {
		if p.Repo == repo && p.Name == name {
			req = p
		}
	}
	isNew := req == nil
	if isNew {
		now := time.Now().UTC()
		req = &Request{
			ID: newID(), Repo: repo, Name: name, First: now,
			Deadline: now.Add(m.opt.AskTimeout), done: make(chan struct{}),
		}
		id := req.ID
		req.timer = time.AfterFunc(m.opt.AskTimeout, func() { m.timeout(id) })
		m.pending[req.ID] = req
	}
	req.Count++
	m.mu.Unlock()
	if isNew {
		m.opt.Audit("guest", "secret.request", repo, map[string]any{"request": req.ID, "name": name}, nil)
		m.notify()
	}

	select {
	case <-req.done:
	case <-ctx.Done():
		return Grant{}, refusal{"no answer"}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !req.allowed {
		return Grant{}, refusal{req.reason}
	}
	if g, ok := m.activeLocked(repo, name, time.Now()); ok {
		return g, nil
	}
	return Grant{}, refusal{"the grant ended"}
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

// Serve answers the calls of one repo container on a unix socket at path.
// The socket is in the instance directory, mode 0700, which only that
// container mounts: the socket is the identity of the repo.
func (m *Manager) Serve(repo, path string) (io.Closer, error) {
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go m.handle(repo, c)
		}
	}()
	return ln, nil
}

func (m *Manager) handle(repo string, c net.Conn) {
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(callTimeout))
	br := bufio.NewReader(io.LimitReader(c, maxCall))
	line, err := br.ReadBytes('\n')
	if err != nil {
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	var call proto.SecretCall
	var rep proto.SecretReply
	if err := json.Unmarshal(line, &call); err != nil {
		rep.Error = "the call is not valid JSON"
	} else {
		switch call.Op {
		case proto.OpSecretGet:
			v, err := m.Read(repo, call.Name)
			if err != nil {
				rep.Error = err.Error()
			}
			rep.Value = v
			defer clear(v)
		case proto.OpSecretRequest:
			// The wait ends early if the caller goes away, for example
			// after Ctrl-C.
			ctx, cancel := context.WithTimeout(context.Background(), m.opt.AskTimeout+callTimeout)
			go func() {
				_, _ = br.ReadByte()
				cancel()
			}()
			g, err := m.ask(ctx, repo, call.Name)
			cancel()
			if err != nil {
				rep.Error = err.Error()
			} else {
				rep.UntilStop = g.UntilStop
				if !g.Until.IsZero() {
					rep.Until = g.Until.Unix()
				}
			}
		default:
			rep.Error = fmt.Sprintf("unknown op %q", call.Op)
		}
	}
	_ = c.SetWriteDeadline(time.Now().Add(callTimeout))
	_ = json.NewEncoder(c).Encode(rep)
}
