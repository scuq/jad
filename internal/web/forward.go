package web

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"regexp"
	"strconv"
	"strings"

	"github.com/scuq/jad/internal/auth"
)

// ForwardHeader names the forward of a request on the link: the repo ID, a
// dot, and the port in the container (ADR-023). The gateway sets it, and
// removes it from each request of a browser.
const ForwardHeader = "X-Jad-Forward"

// fwdCookie holds the forward that the forward origin shows in a browser.
// A dev server uses paths from the root, as /assets/app.js, so the origin
// serves one forward at a time and not a forward under a path prefix.
const fwdCookie = "jad-fwd"

// fwdOpen is the path that selects a forward: /_jad/open/REPO/PORT.
const fwdOpen = "/_jad/open/"

var repoID = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// GatewayForwards returns the handler of the forward origin of the gateway,
// on the port after the preview origin. It needs the session of the user,
// and it sends each request to the daemon of that user. The daemon serves
// only a port with a forward. The page of a dev server is untrusted, so
// the session cookie and the forward cookie never reach it.
func GatewayForwards(opt GatewayOptions) http.Handler {
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	g := &gateway{opt: opt}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host = "http", "jad"
			pr.Out.Host = pr.In.Host
			for k := range pr.Out.Header {
				if strings.HasPrefix(k, "X-Jad-") {
					pr.Out.Header.Del(k)
				}
			}
			pr.Out.Header.Del("Cookie")
			for _, c := range pr.In.Cookies() {
				if c.Name != auth.CookieName && c.Name != fwdCookie {
					pr.Out.AddCookie(c)
				}
			}
			fwd, _ := pr.In.Context().Value(ctxForward{}).(string)
			pr.Out.Header.Set(ForwardHeader, fwd)
		},
		// The dev server must not replace the cookies of the gateway.
		ModifyResponse: func(res *http.Response) error {
			keep := res.Header.Values("Set-Cookie")[:0:0]
			for _, v := range res.Header.Values("Set-Cookie") {
				name, _, _ := strings.Cut(v, "=")
				name = strings.TrimSpace(name)
				if !strings.EqualFold(name, auth.CookieName) && !strings.EqualFold(name, fwdCookie) {
					keep = append(keep, v)
				}
			}
			res.Header.Del("Set-Cookie")
			for _, v := range keep {
				res.Header.Add("Set-Cookie", v)
			}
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
				g.opt.Log.Warn("gateway forward", "err", err)
			}
			http.Error(w, "jad: the jad daemon of this user is not connected", http.StatusBadGateway)
		},
		ErrorLog: slog.NewLogLogger(opt.Log.Handler(), slog.LevelDebug),
	}
	port := opt.Port + 2
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, ok := g.hostOK(r, port)
		if !ok {
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		sess, ok := opt.Sessions.Lookup(r)
		if !ok {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "jad: log in at "+origin(host, opt.Port)+"/ first, then open the forward from the Ports view again", http.StatusUnauthorized)
			return
		}
		if rest, ok := strings.CutPrefix(r.URL.Path, fwdOpen); ok {
			w.Header().Set("Cache-Control", "no-store")
			repo, p, _ := strings.Cut(rest, "/")
			n, err := strconv.Atoi(p)
			if !repoID.MatchString(repo) || err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != p {
				http.Error(w, "jad: no such forward", http.StatusNotFound)
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name: fwdCookie, Value: repo + "." + p, Path: "/",
				Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
			})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		c, err := r.Cookie(fwdCookie)
		repo, p, _ := strings.Cut(cookieValue(c, err), ".")
		if n, err := strconv.Atoi(p); !repoID.MatchString(repo) || err != nil || n < 1 || n > 65535 {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "jad: open the forward from the Ports view of jad first", http.StatusNotFound)
			return
		}
		ctx, cancel := sessionCtx(r.Context(), sess)
		defer cancel()
		ctx = context.WithValue(context.WithValue(ctx, ctxUID{}, sess.Owner.UID), ctxForward{}, repo+"."+p)
		proxy.ServeHTTP(w, r.WithContext(ctx))
	})
}

type ctxForward struct{}

func cookieValue(c *http.Cookie, err error) string {
	if err != nil {
		return ""
	}
	return c.Value
}
