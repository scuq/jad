package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/scuq/jad/internal/auth"
	"github.com/scuq/jad/internal/daemon"
	"github.com/scuq/jad/internal/realtime"
)

// Options configure the web server.
type Options struct {
	Daemon   *daemon.Daemon
	Hub      *realtime.Hub
	Sessions *auth.Store
	Limiter  *auth.Limiter
	// Login checks the password of the user of the daemon. A refusal
	// implements AccountRefused() bool. Each other error is a fault.
	Login func(password []byte) error
	// NoPassword reports a build without a password check, as on macOS.
	// The login page then offers only jad open and the desktop app.
	NoPassword bool
	User       string // the user of the daemon, for GET /api/me
	Port       int    // the listen port: the Host must be 127.0.0.1:Port or localhost:Port
	Log        *slog.Logger
	// Audit records a security event in the audit log.
	Audit func(action string, detail map[string]any, err error)
	// FailDelay is the wait after a failed login.
	FailDelay time.Duration
	// Files are the client files. FS() if nil.
	Files fs.FS
}

// csp permits only files of this server: no inline script, no eval, no
// frame, and no connection to another host. style-src-elem permits inline
// style elements, because xterm.js and Monaco make them (farglass ADR-027).
// style-src-attr permits inline style attributes, because Monaco writes
// the position of its lines and its gutter into the markup. Without it,
// the line numbers and the text of the editor do not line up. A style
// attribute cannot run script. frame-src permits only the preview origin,
// so a link in a preview cannot load another site into the frame.
func cspFor(port int) string {
	return cspFrames(fmt.Sprintf("https://127.0.0.1:%[1]d https://localhost:%[1]d", port+1))
}

// cspFrames returns the CSP with frames permitted from the origins frames.
func cspFrames(frames string) string {
	return "default-src 'self'; script-src 'self'; style-src 'self'; " +
		"style-src-elem 'self' 'unsafe-inline'; style-src-attr 'unsafe-inline'; " +
		"img-src 'self' data: blob:; font-src 'self'; " +
		"connect-src 'self'; worker-src 'self'; object-src 'none'; base-uri 'none'; " +
		"frame-src " + frames + "; " +
		"form-action 'self'; frame-ancestors 'none'"
}

var securityHeaders = [][2]string{
	{"Cross-Origin-Opener-Policy", "same-origin"},
	{"Cross-Origin-Embedder-Policy", "require-corp"},
	{"Cross-Origin-Resource-Policy", "same-origin"},
	{"Referrer-Policy", "no-referrer"},
	{"X-Frame-Options", "DENY"},
	{"X-Content-Type-Options", "nosniff"},
}

type server struct {
	opt Options
	// linked is the session of each request in a daemon of the gateway,
	// or nil.
	linked  *auth.Session
	csp     string
	hosts   map[string]bool
	loginMu sync.Mutex
}

// New returns the handler of the web interface.
func New(opt Options) http.Handler {
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	if opt.Audit == nil {
		opt.Audit = func(string, map[string]any, error) {}
	}
	if opt.Files == nil {
		opt.Files = FS()
	}
	s := &server{opt: opt, csp: cspFor(opt.Port), hosts: map[string]bool{
		fmt.Sprintf("127.0.0.1:%d", opt.Port): true,
		fmt.Sprintf("localhost:%d", opt.Port): true,
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/session", s.redeem)
	mux.HandleFunc("DELETE /api/session", s.logout)
	mux.HandleFunc("GET /api/me", s.me)
	mux.Handle("/api/v1/", s.require(http.StripPrefix("/api", opt.Daemon.Handler())))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such API path"})
	})
	mux.HandleFunc("GET /ws", s.events)
	mux.HandleFunc("GET /ws/term", s.term)
	mux.HandleFunc("GET /ws/lsp", s.lsp)
	mux.HandleFunc("/", s.static)
	return s.guard(mux)
}

// Linked returns the handler of a daemon in the gateway mode (ADR-019). It
// gets each request from the gateway over the link, so it has no login and
// no check of the Host, the Origin, or the session: the gateway did them.
// opt.Sessions, opt.Limiter, opt.Login, and opt.Port are not used.
func Linked(opt Options) http.Handler {
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	s := &server{opt: opt, linked: auth.Permanent()}
	mux := http.NewServeMux()
	mux.Handle("/api/v1/", http.StripPrefix("/api", opt.Daemon.Handler()))
	mux.HandleFunc("GET /ws", s.events)
	mux.HandleFunc("GET /ws/term", s.term)
	mux.HandleFunc("GET /ws/lsp", s.lsp)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeErr(w, http.StatusNotFound, "no such path on the link")
	})
	return mux
}

// guard sets the security headers and refuses a request with another Host
// or, if the request changes state, with another Origin. The Host check
// stops DNS rebinding: a page of another site that resolves its name to
// 127.0.0.1 sends its own name as Host.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		for _, kv := range securityHeaders {
			h.Set(kv[0], kv[1])
		}
		h.Set("Content-Security-Policy", s.csp)
		if !s.hosts[strings.ToLower(r.Host)] {
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		if needsOrigin(r) && !strings.EqualFold(r.Header.Get("Origin"), "https://"+r.Host) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "the request comes from another origin"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func needsOrigin(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return strings.HasPrefix(r.URL.Path, "/ws")
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, text string) {
	writeJSON(w, code, map[string]string{"error": text})
}

// security records a login event. No password, ticket, or token goes into
// it.
func (s *server) security(event, result, reason string) {
	if result == "accepted" {
		s.opt.Log.Info("security", "event", event, "result", result, "reason", reason)
		s.opt.Audit(event, map[string]any{"result": result}, nil)
		return
	}
	s.opt.Log.Warn("security", "event", event, "result", result, "reason", reason)
	s.opt.Audit(event, map[string]any{"result": result, "reason": reason}, errors.New(reason))
}

func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "the request body is not valid JSON for this path")
		return false
	}
	return true
}

type refusal interface {
	error
	AccountRefused() bool
}

// login checks a password through PAM. One login runs at a time, and each
// failure waits FailDelay before the answer, so a guess takes at least
// that long.
func (s *server) login(w http.ResponseWriter, r *http.Request) {
	if !s.loginMu.TryLock() {
		writeErr(w, http.StatusTooManyRequests, "another login runs: try again")
		return
	}
	defer s.loginMu.Unlock()
	if wait := s.opt.Limiter.Blocked(); wait > 0 {
		s.security("login", "refused", "blocked")
		secs := int(wait.Round(time.Second) / time.Second)
		w.Header().Set("Retry-After", fmt.Sprint(secs))
		writeErr(w, http.StatusTooManyRequests, fmt.Sprintf("too many failed logins: try again in %d seconds", secs))
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if !readBody(w, r, &in) {
		return
	}
	if in.Password == "" {
		writeErr(w, http.StatusBadRequest, "the password is empty")
		return
	}
	err := s.opt.Login([]byte(in.Password))
	var rf refusal
	switch {
	case err == nil:
	case errors.As(err, &rf):
		s.opt.Limiter.Failed()
		time.Sleep(s.opt.FailDelay)
		if rf.AccountRefused() {
			// Only a correct password gets the cause.
			s.security("login", "refused", "account")
			writeErr(w, http.StatusForbidden, rf.Error())
			return
		}
		s.security("login", "refused", "password")
		writeErr(w, http.StatusUnauthorized, "the password is not correct")
		return
	default:
		// A fault of the host refuses the login and does not count.
		s.opt.Log.Error("security", "event", "login", "result", "refused", "reason", "fault", "err", err)
		s.opt.Audit("login", map[string]any{"result": "refused", "reason": "fault"}, err)
		writeErr(w, http.StatusInternalServerError, "the password check failed: see the daemon log, or use jad open")
		return
	}
	s.opt.Limiter.Succeeded()
	auth.SetCookie(w, s.opt.Sessions.NewSession())
	s.security("login", "accepted", "password")
	w.WriteHeader(http.StatusNoContent)
}

// redeem turns a ticket from jad open into a session.
func (s *server) redeem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Ticket string `json:"ticket"`
	}
	if !readBody(w, r, &in) {
		return
	}
	token, ok := s.opt.Sessions.Redeem(in.Ticket)
	if !ok {
		s.security("session", "refused", "ticket")
		writeErr(w, http.StatusForbidden, "the ticket expired, was used, or is not known")
		return
	}
	auth.SetCookie(w, token)
	s.security("session", "accepted", "ticket")
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	s.opt.Sessions.Remove(r)
	auth.ClearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.opt.Sessions.Lookup(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "not logged in", "password": !s.opt.NoPassword})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": s.opt.User, "expires": sess.Expires.UTC(), "preview_port": s.opt.Port + 1})
}

// lookup returns the session of r.
func (s *server) lookup(r *http.Request) (*auth.Session, bool) {
	if s.linked != nil {
		return s.linked, true
	}
	return s.opt.Sessions.Lookup(r)
}

func (s *server) require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.lookup(r); !ok {
			writeErr(w, http.StatusUnauthorized, "not logged in")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sessionCtx ends at the end of the session, so a logout or the expiry also
// closes the WebSockets of that session.
func sessionCtx(parent context.Context, sess *auth.Session) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithDeadline(parent, sess.Expires)
	go func() {
		select {
		case <-sess.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

// accept checks the session and opens a WebSocket.
func (s *server) accept(w http.ResponseWriter, r *http.Request) (*websocket.Conn, context.Context, context.CancelFunc, bool) {
	sess, ok := s.lookup(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "not logged in")
		return nil, nil, nil, false
	}
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil, nil, nil, false
	}
	ctx, cancel := sessionCtx(r.Context(), sess)
	return c, ctx, cancel, true
}

// events is the JSON event socket.
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	c, ctx, cancel, ok := s.accept(w, r)
	if !ok {
		return
	}
	defer cancel()
	_ = s.opt.Hub.Serve(ctx, c)
	_ = c.Close(websocket.StatusNormalClosure, "")
}

// static serves the client files. A path with no file extension gets
// index.html, so the client can route. Vite puts a hash of the content
// into each name below assets/, so those files never change.
func (s *server) static(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeErr(w, http.StatusMethodNotAllowed, "only GET and HEAD")
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	if st, err := fs.Stat(s.opt.Files, name); err != nil || st.IsDir() {
		if strings.Contains(path.Base(name), ".") {
			http.NotFound(w, r)
			return
		}
		name = "index.html"
	}
	// Go has no type for this extension. A browser reads a manifest only
	// with its own type.
	if path.Ext(name) == ".webmanifest" {
		w.Header().Set("Content-Type", "application/manifest+json")
	}
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, s.opt.Files, name)
}

// TicketHandler returns the handler of POST /v1/login-ticket on the
// control socket, which only the user of the daemon can reach.
func TicketHandler(st *auth.Store, port int, audit func(action string, detail map[string]any, err error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t := st.Ticket()
		if audit != nil {
			audit("login.ticket", nil, nil)
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"ticket": t,
			"url":    fmt.Sprintf("https://127.0.0.1:%d/#ticket=%s", port, t),
		})
	})
}
