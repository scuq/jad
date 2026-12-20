package gateway

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/scuq/jad/internal/auth"
	"github.com/scuq/jad/internal/peercred"
)

func yamuxConfig() *yamux.Config {
	c := yamux.DefaultConfig()
	c.LogOutput = io.Discard
	return c
}

// Ticket is the answer of the gateway to a ticket request of a daemon.
type Ticket struct {
	Ticket string `json:"ticket"`
	URL    string `json:"url"`
	// CA is the PEM certificate of the CA of the gateway, or empty if the
	// gateway uses a certificate of the administrator.
	CA string `json:"ca"`
}

type link struct {
	sess *yamux.Session
	rt   *http.Transport
}

// Links holds the link of the daemon of each user, on the gateway side.
type Links struct {
	Sessions *auth.Store
	// URL is the start of the link of a ticket, for example
	// https://localhost:7433/.
	URL string
	CA  string
	Log *slog.Logger
	// Member returns the user name of uid, or an error if uid cannot use
	// the gateway. Member of this package if nil.
	Member func(uid int) (string, error)

	mu      sync.Mutex
	m       map[int]*link
	changed chan struct{}
}

func (l *Links) init() {
	if l.m == nil {
		l.m = map[int]*link{}
		l.changed = make(chan struct{})
	}
}

// RoundTripper returns the transport to the daemon of uid, or nil.
func (l *Links) RoundTripper(uid int) http.RoundTripper {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.init()
	if k := l.m[uid]; k != nil {
		return k.rt
	}
	return nil
}

// Wait waits until the daemon of uid has a link or ctx ends.
func (l *Links) Wait(ctx context.Context, uid int) bool {
	for {
		l.mu.Lock()
		l.init()
		_, ok := l.m[uid]
		ch := l.changed
		l.mu.Unlock()
		if ok {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-ch:
		}
	}
}

func (l *Links) set(uid int, k *link) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.init()
	if old := l.m[uid]; old != nil {
		_ = old.sess.Close()
	}
	l.m[uid] = k
	close(l.changed)
	l.changed = make(chan struct{})
}

func (l *Links) drop(uid int, k *link) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m[uid] == k {
		delete(l.m, uid)
	}
}

// Serve accepts the links of the daemons on ln until ctx ends.
func (l *Links) Serve(ctx context.Context, ln net.Listener) error {
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go l.handle(ctx, c)
	}
}

// handle takes the user from the kernel, not from the daemon, and refuses
// a user outside Group. A new link of a user replaces the old one.
func (l *Links) handle(ctx context.Context, c net.Conn) {
	_, uid, err := peercred.Of(c)
	member := l.Member
	if member == nil {
		member = Member
	}
	var name string
	if err == nil {
		name, err = member(uid)
	}
	if err != nil {
		l.Log.Warn("security", "event", "link", "result", "refused", "reason", err.Error(), "uid", uid)
		_ = c.Close()
		return
	}
	sess, err := yamux.Client(c, yamuxConfig())
	if err != nil {
		_ = c.Close()
		return
	}
	k := &link{sess: sess, rt: &http.Transport{
		DialContext:         func(context.Context, string, string) (net.Conn, error) { return sess.Open() },
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     time.Minute,
	}}
	l.set(uid, k)
	l.Log.Info("security", "event", "link", "result", "accepted", "user", name, "uid", uid)
	owner := auth.Owner{UID: uid, User: name}
	srv := &http.Server{Handler: l.control(owner), ReadHeaderTimeout: 5 * time.Second}
	stop := context.AfterFunc(ctx, func() { _ = sess.Close() })
	_ = srv.Serve(sess)
	stop()
	l.drop(uid, k)
	k.rt.CloseIdleConnections()
	_ = sess.Close()
	l.Log.Info("link closed", "user", name, "uid", uid)
}

// control answers the requests of a daemon: only POST /ticket, for jad
// open. The ticket logs in the owner of the link and no other user.
func (l *Links) control(owner auth.Owner) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /ticket", func(w http.ResponseWriter, _ *http.Request) {
		t := l.Sessions.TicketFor(owner)
		l.Log.Info("security", "event", "login.ticket", "result", "accepted", "user", owner.User, "uid", owner.UID)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(Ticket{Ticket: t, URL: l.URL + "#ticket=" + t, CA: l.CA})
	})
	return mux
}
