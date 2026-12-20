package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/scuq/jad/internal/peercred"
)

// Link is the link of a daemon to the gateway, on the daemon side.
type Link struct {
	Path    string
	Handler http.Handler
	Log     *slog.Logger
	// Peer returns the user ID that the gateway must have. UID(User) if
	// nil.
	Peer func() (int, error)

	mu   sync.Mutex
	sess *yamux.Session
}

// errPeer is a link socket of another user than the gateway.
var errPeer = errors.New("the link socket does not belong to the gateway")

// Run connects to the gateway, serves its requests, and connects again
// after a break, until ctx ends.
func (k *Link) Run(ctx context.Context) {
	wait := time.Second
	for ctx.Err() == nil {
		err := k.serve(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			k.Log.Warn("gateway link", "socket", k.Path, "err", err, "retry", wait)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

func (k *Link) serve(ctx context.Context) error {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", k.Path)
	if err != nil {
		return err
	}
	// Only the gateway can own the socket: /run/jad belongs to it. The
	// check also covers a host with no such user.
	peer := k.Peer
	if peer == nil {
		peer = func() (int, error) { return UID(User) }
	}
	want, err := peer()
	if err != nil {
		_ = c.Close()
		return err
	}
	if _, uid, err := peercred.Of(c); err != nil || uid != want {
		_ = c.Close()
		return errPeer
	}
	sess, err := yamux.Server(c, yamuxConfig())
	if err != nil {
		_ = c.Close()
		return err
	}
	k.mu.Lock()
	k.sess = sess
	k.mu.Unlock()
	k.Log.Info("gateway link up", "socket", k.Path)
	stop := context.AfterFunc(ctx, func() { _ = sess.Close() })
	defer stop()
	srv := &http.Server{Handler: k.Handler, ReadHeaderTimeout: 10 * time.Second}
	err = srv.Serve(sess)
	k.mu.Lock()
	k.sess = nil
	k.mu.Unlock()
	_ = sess.Close()
	if errors.Is(err, yamux.ErrSessionShutdown) || errors.Is(err, net.ErrClosed) {
		err = errors.New("the gateway closed the link")
	}
	return err
}

// Ticket asks the gateway for a login ticket of the user of the daemon.
func (k *Link) Ticket(ctx context.Context) (Ticket, error) {
	var t Ticket
	k.mu.Lock()
	sess := k.sess
	k.mu.Unlock()
	if sess == nil {
		return t, errors.New("the daemon has no link to jad-gateway: see 'systemctl status jad-gateway'")
	}
	c := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext:       func(context.Context, string, string) (net.Conn, error) { return sess.Open() },
		DisableKeepAlives: true,
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://jad/ticket", nil)
	if err != nil {
		return t, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return t, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return t, fmt.Errorf("the gateway refused the ticket: %s", resp.Status)
	}
	return t, json.NewDecoder(resp.Body).Decode(&t)
}

// TicketHandler returns the handler of POST /v1/login-ticket on the
// control socket in the gateway mode.
func (k *Link) TicketHandler(audit func(action string, detail map[string]any, err error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t, err := k.Ticket(r.Context())
		if audit != nil {
			audit("login.ticket", map[string]any{"gateway": true}, err)
		}
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ticket": t.Ticket, "url": t.URL, "ca": t.CA, "gateway": true})
	})
}
