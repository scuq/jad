package web

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/scuq/jad/internal/auth"
)

// Links gives the link of the daemon of each user to the gateway.
type Links interface {
	// RoundTripper returns the transport to the daemon of uid, or nil if
	// that daemon has no link.
	RoundTripper(uid int) http.RoundTripper
	// Wait waits until the daemon of uid has a link, and reports whether
	// it has one.
	Wait(ctx context.Context, uid int) bool
}

// GatewayOptions configure the web server of the gateway (ADR-019).
type GatewayOptions struct {
	Sessions *auth.Store
	Links    Links
	// Login checks the user name and the password. A refusal is an
	// *auth.Refusal. Each other error is a fault.
	Login func(ctx context.Context, user, password, addr string) (auth.Owner, error)
	Port  int // the listen port of the workbench, the previews are on Port+1, the forwards on Port+2
	// Host reports whether the gateway answers to the hostname of a
	// request. Nil permits each hostname.
	Host func(hostname string) bool
	// HSTS sends Strict-Transport-Security: only with a certificate of
	// the administrator, which the browser trusts.
	HSTS bool
	// LinkWait is the time that a login waits for the link of the daemon.
	LinkWait time.Duration
	Log      *slog.Logger
	Files    fs.FS
}

// maxLogins limits the logins that run at a time.
const maxLogins = 32

// userName is the form of a user name that the gateway sends to PAM.
var userName = regexp.MustCompile(`^[a-z_][a-z0-9_.-]{0,31}$`)

type ctxUID struct{}

type gateway struct {
	opt    GatewayOptions
	files  *server
	proxy  *httputil.ReverseProxy
	logins chan struct{}
}

// Gateway returns the handlers of the workbench and of the previews of the
// gateway. The gateway logs in each user and sends each request with a
// session to the daemon of the user of that session.
func Gateway(opt GatewayOptions) (ui, previews http.Handler) {
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	if opt.Files == nil {
		opt.Files = FS()
	}
	if opt.LinkWait == 0 {
		opt.LinkWait = 15 * time.Second
	}
	g := &gateway{opt: opt, files: &server{opt: Options{Files: opt.Files}}, logins: make(chan struct{}, maxLogins)}
	g.proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host = "http", "jad"
			pr.Out.Host = pr.In.Host
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Del("Authorization")
			for k := range pr.Out.Header {
				if strings.HasPrefix(k, "X-Jad-") {
					pr.Out.Header.Del(k)
				}
			}
			if pr.In.Context().Value(ctxPreview{}) != nil {
				pr.Out.Header.Set("X-Jad-Preview", "1")
			}
		},
		// Only the gateway sets the session cookie.
		ModifyResponse: func(res *http.Response) error {
			res.Header.Del("Set-Cookie")
			return nil
		},
		Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
			uid, _ := r.Context().Value(ctxUID{}).(int)
			rt := g.opt.Links.RoundTripper(uid)
			if rt == nil {
				return nil, errNoLink
			}
			return rt.RoundTrip(r)
		}),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() == nil {
				g.opt.Log.Warn("gateway proxy", "path", r.URL.Path, "err", err)
			}
			writeErr(w, http.StatusBadGateway, "the jad daemon of this user is not connected: run 'jad install --now' as this user")
		},
		ErrorLog: slog.NewLogLogger(opt.Log.Handler(), slog.LevelDebug),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", g.login)
	mux.HandleFunc("POST /api/session", g.redeem)
	mux.HandleFunc("DELETE /api/session", g.logout)
	mux.HandleFunc("GET /api/me", g.me)
	mux.HandleFunc("/api/v1/", g.forward)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeErr(w, http.StatusNotFound, "no such API path")
	})
	mux.HandleFunc("GET /ws", g.forward)
	mux.HandleFunc("GET /ws/term", g.forward)
	mux.HandleFunc("GET /ws/lsp", g.forward)
	mux.HandleFunc("/", g.files.static)
	return g.guard(mux, opt.Port), g.previews()
}

var errNoLink = errors.New("no link")

type ctxPreview struct{}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// hostOK reports whether the Host of r names this gateway on port.
func (g *gateway) hostOK(r *http.Request, port int) (string, bool) {
	host, p, err := net.SplitHostPort(r.Host)
	if err != nil || p != strconv.Itoa(port) {
		return "", false
	}
	host = strings.ToLower(host)
	return host, g.opt.Host == nil || g.opt.Host(host)
}

// origin returns the origin of host and port for a header.
func origin(host string, port int) string {
	return "https://" + net.JoinHostPort(host, strconv.Itoa(port))
}

func (g *gateway) guard(next http.Handler, port int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		for _, kv := range securityHeaders {
			h.Set(kv[0], kv[1])
		}
		if g.opt.HSTS {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		host, ok := g.hostOK(r, port)
		if !ok {
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		h.Set("Content-Security-Policy", cspFrames(origin(host, port+1)))
		if needsOrigin(r) && !strings.EqualFold(r.Header.Get("Origin"), "https://"+r.Host) {
			writeErr(w, http.StatusForbidden, "the request comes from another origin")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// security records a login event in one fixed form. No password, ticket,
// or token goes into it.
func (g *gateway) security(event, result, reason, user, addr string) {
	lvl := slog.LevelWarn
	if result == "accepted" {
		lvl = slog.LevelInfo
	}
	g.opt.Log.Log(context.Background(), lvl, "security", "event", event, "result", result,
		"reason", reason, "user", user, "addr", addr)
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (g *gateway) login(w http.ResponseWriter, r *http.Request) {
	addr := remoteIP(r)
	select {
	case g.logins <- struct{}{}:
		defer func() { <-g.logins }()
	default:
		g.security("login", "refused", "busy", "", addr)
		writeErr(w, http.StatusTooManyRequests, "too many logins run: try again")
		return
	}
	var in struct {
		User     string `json:"user"`
		Password string `json:"password"`
	}
	if !readBody(w, r, &in) {
		return
	}
	if !userName.MatchString(in.User) || in.Password == "" {
		writeErr(w, http.StatusBadRequest, "give a user name and a password")
		return
	}
	owner, err := g.opt.Login(r.Context(), in.User, in.Password, addr)
	in.Password = ""
	var rf *auth.Refusal
	switch {
	case err == nil:
	case errors.As(err, &rf):
		g.security("login", "refused", http.StatusText(rf.Status), in.User, addr)
		if rf.RetryAfter > 0 {
			w.Header().Set("Retry-After", fmt.Sprint(int(rf.RetryAfter.Round(time.Second)/time.Second)))
		}
		writeErr(w, rf.Status, rf.Text)
		return
	default:
		g.opt.Log.Error("security", "event", "login", "result", "refused", "reason", "fault",
			"user", in.User, "addr", addr, "err", err)
		writeErr(w, http.StatusInternalServerError, "the login failed: see the log of jad-gateway")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), g.opt.LinkWait)
	defer cancel()
	if !g.opt.Links.Wait(ctx, owner.UID) {
		g.security("login", "accepted", "no daemon", owner.User, addr)
	} else {
		g.security("login", "accepted", "password", owner.User, addr)
	}
	auth.SetCookie(w, g.opt.Sessions.NewSessionFor(owner))
	w.WriteHeader(http.StatusNoContent)
}

func (g *gateway) redeem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Ticket string `json:"ticket"`
	}
	if !readBody(w, r, &in) {
		return
	}
	token, ok := g.opt.Sessions.Redeem(in.Ticket)
	if !ok {
		g.security("session", "refused", "ticket", "", remoteIP(r))
		writeErr(w, http.StatusForbidden, "the ticket expired, was used, or is not known")
		return
	}
	auth.SetCookie(w, token)
	g.security("session", "accepted", "ticket", "", remoteIP(r))
	w.WriteHeader(http.StatusNoContent)
}

// logout ends the session. That also closes its WebSockets to the daemon.
func (g *gateway) logout(w http.ResponseWriter, r *http.Request) {
	g.opt.Sessions.Remove(r)
	auth.ClearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (g *gateway) me(w http.ResponseWriter, r *http.Request) {
	sess, ok := g.opt.Sessions.Lookup(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "not logged in", "gateway": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user": sess.Owner.User, "expires": sess.Expires.UTC(), "gateway": true,
		"preview_port": g.opt.Port + 1, "preview_prefix": fmt.Sprintf("/u/%d", sess.Owner.UID),
		"forward_port": g.opt.Port + 2,
	})
}

// forward sends a request with a session to the daemon of its user. The
// request ends with the session, so a logout closes its WebSockets.
func (g *gateway) forward(w http.ResponseWriter, r *http.Request) {
	sess, ok := g.opt.Sessions.Lookup(r)
	if !ok || sess.Owner.UID <= 0 {
		writeErr(w, http.StatusUnauthorized, "not logged in")
		return
	}
	ctx, cancel := sessionCtx(r.Context(), sess)
	defer cancel()
	g.proxy.ServeHTTP(w, r.WithContext(context.WithValue(ctx, ctxUID{}, sess.Owner.UID)))
}

// previews returns the handler of the preview origin. A request is
// GET /u/UID/TOKEN/PATH. The token of the daemon of UID is the only check:
// the preview origin has no session.
func (g *gateway) previews() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if _, ok := g.hostOK(r, g.opt.Port+1); !ok {
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, "/u/")
		id, rest, _ := strings.Cut(rest, "/")
		uid, err := strconv.Atoi(id)
		if !ok || err != nil || uid <= 0 || strconv.Itoa(uid) != id {
			http.NotFound(w, r)
			return
		}
		out := r.Clone(context.WithValue(context.WithValue(r.Context(), ctxUID{}, uid), ctxPreview{}, true))
		out.URL.Path, out.URL.RawPath = "/"+rest, ""
		g.proxy.ServeHTTP(w, out)
	})
}
