// Package loginhelper is the login helper of the gateway (ADR-019). It runs
// as root with no network, reads one request line from the gateway, checks
// the password through PAM, and starts the daemon of the user.
//
// The helper keeps the rate limits, not the gateway: a fault in the network
// code of the gateway cannot reset them.
package loginhelper

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/scuq/jad/internal/auth"
	"github.com/scuq/jad/internal/gateway"
)

// Options configure the helper.
type Options struct {
	// Authenticate checks the password through PAM. A refusal implements
	// AccountRefused() bool. Each other error is a fault.
	Authenticate func(user string, password []byte) error
	// Account returns the user ID of user, and an error if that user is
	// not in the group of the gateway.
	Account func(user string) (int, error)
	// Start starts the daemon of the user. The gateway waits for its link.
	Start func(user string, uid int) error
	// Peer checks the peer of a connection: only the gateway can ask.
	Peer func(c net.Conn) error
	// Delay is the wait after a failure.
	Delay  time.Duration
	Limits *auth.Limiters
	Log    *slog.Logger
}

// maxActive limits the requests that run at a time.
const maxActive = 32

// userName is the form of a user name that the helper sends to PAM.
var userName = regexp.MustCompile(`^[a-z_][a-z0-9_.-]{0,31}$`)

// wrong is the text of each failure. It does not tell if the user exists.
const wrong = "the user name or the password is not correct"

type helper struct {
	opt    Options
	active chan struct{}
	wg     sync.WaitGroup
}

// Serve answers the requests on ln until ctx ends.
func Serve(ctx context.Context, ln net.Listener, opt Options) error {
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	if opt.Limits == nil {
		opt.Limits = auth.NewLimiters()
	}
	h := &helper{opt: opt, active: make(chan struct{}, maxActive)}
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	defer h.wg.Wait()
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		h.wg.Add(1)
		go func() {
			defer h.wg.Done()
			h.handle(c)
		}()
	}
}

func (h *helper) handle(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(time.Minute))
	if err := h.opt.Peer(c); err != nil {
		h.opt.Log.Warn("security", "event", "helper", "result", "refused", "reason", err.Error())
		return
	}
	line, err := bufio.NewReaderSize(c, 4096).ReadSlice('\n')
	if err != nil {
		return
	}
	var req gateway.HelperRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return
	}
	clear(line)
	rep := h.check(req)
	req.Password = ""
	_ = json.NewEncoder(c).Encode(rep)
}

type refusal interface {
	error
	AccountRefused() bool
}

func (h *helper) check(req gateway.HelperRequest) gateway.HelperReply {
	select {
	case h.active <- struct{}{}:
		defer func() { <-h.active }()
	default:
		h.event("refused", "busy", req)
		return gateway.HelperReply{Status: http.StatusTooManyRequests, Text: "too many logins run: try again"}
	}
	keys := []string{"addr " + req.Addr, "user " + req.User}
	if wait := h.opt.Limits.Blocked(keys...); wait > 0 {
		h.event("refused", "blocked", req)
		secs := int((wait + time.Second - 1) / time.Second)
		return gateway.HelperReply{Status: http.StatusTooManyRequests, RetryAfter: secs,
			Text: "too many failed logins: try again later"}
	}
	fail := func(reason string) gateway.HelperReply {
		h.opt.Limits.Failed(keys...)
		time.Sleep(h.opt.Delay)
		h.event("refused", reason, req)
		return gateway.HelperReply{Status: http.StatusUnauthorized, Text: wrong}
	}
	if !userName.MatchString(req.User) || req.User == "root" || req.Password == "" {
		return fail("name")
	}
	err := h.opt.Authenticate(req.User, []byte(req.Password))
	var rf refusal
	switch {
	case err == nil:
	case errors.As(err, &rf) && rf.AccountRefused():
		// Only a correct password gets the cause.
		h.opt.Limits.Failed(keys...)
		time.Sleep(h.opt.Delay)
		h.event("refused", "account", req)
		return gateway.HelperReply{Status: http.StatusForbidden, Text: rf.Error()}
	case errors.As(err, &rf):
		return fail("password")
	default:
		h.opt.Log.Error("security", "event", "login", "result", "refused", "reason", "fault",
			"user", req.User, "addr", req.Addr, "err", err)
		return gateway.HelperReply{}
	}
	uid, err := h.opt.Account(req.User)
	if err != nil || uid == 0 {
		h.opt.Limits.Failed(keys...)
		h.event("refused", "group", req)
		return gateway.HelperReply{Status: http.StatusForbidden,
			Text: "this user is not in the group " + gateway.Group + ": ask the administrator"}
	}
	h.opt.Limits.Succeeded("user " + req.User)
	if err := h.opt.Start(req.User, uid); err != nil {
		h.opt.Log.Warn("start the daemon", "user", req.User, "uid", uid, "err", err)
	}
	h.event("accepted", "password", req)
	return gateway.HelperReply{OK: true, UID: uid, User: req.User}
}

// event records a login in one fixed form. No password goes into it.
func (h *helper) event(result, reason string, req gateway.HelperRequest) {
	lvl := slog.LevelWarn
	if result == "accepted" {
		lvl = slog.LevelInfo
	}
	h.opt.Log.Log(context.Background(), lvl, "security", "event", "login", "result", result,
		"reason", reason, "user", req.User, "addr", req.Addr)
}
