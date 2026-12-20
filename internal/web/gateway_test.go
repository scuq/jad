package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/scuq/jad/internal/auth"
)

// fakeLinks sends the requests of each uid to a handler in the process.
type fakeLinks struct {
	mu   sync.Mutex
	seen []*http.Request
	up   map[int]bool
}

func (f *fakeLinks) RoundTripper(uid int) http.RoundTripper {
	if !f.up[uid] {
		return nil
	}
	return roundTripper(func(r *http.Request) (*http.Response, error) {
		f.mu.Lock()
		f.seen = append(f.seen, r)
		f.mu.Unlock()
		rec := httptest.NewRecorder()
		rec.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(rec, "uid "+r.Header.Get("X-Test-UID"))
		return rec.Result(), nil
	})
}

func (f *fakeLinks) Wait(_ context.Context, uid int) bool { return f.up[uid] }

func (f *fakeLinks) last() *http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.seen[len(f.seen)-1]
}

const gwHost = "host.example:7433"

func gatewayFixture(t *testing.T) (http.Handler, http.Handler, *fakeLinks, *auth.Store) {
	t.Helper()
	links := &fakeLinks{up: map[int]bool{1000: true}}
	st := auth.NewStore()
	ui, pv := Gateway(GatewayOptions{
		Sessions: st, Links: links, Port: 7433,
		Host:  func(h string) bool { return h == "host.example" },
		Files: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}},
		Login: func(_ context.Context, user, pw, _ string) (auth.Owner, error) {
			if user == "alice" && pw == "secret" {
				return auth.Owner{UID: 1000, User: "alice"}, nil
			}
			return auth.Owner{}, &auth.Refusal{Status: http.StatusUnauthorized, Text: "the user name or the password is not correct"}
		},
		LinkWait: time.Millisecond,
	})
	return ui, pv, links, st
}

func gwDo(h http.Handler, method, host, path, body, cookie string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = host
	r.Header.Set("Origin", "https://"+host)
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: cookie})
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func gwCookie(rec *httptest.ResponseRecorder) string {
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.CookieName {
			return c.Value
		}
	}
	return ""
}

func TestGatewayLoginAndForward(t *testing.T) {
	ui, _, links, _ := gatewayFixture(t)
	if rec := gwDo(ui, "GET", gwHost, "/api/me", "", ""); rec.Code != http.StatusUnauthorized ||
		!strings.Contains(rec.Body.String(), `"gateway":true`) {
		t.Fatalf("me before login: %d %s", rec.Code, rec.Body)
	}
	if rec := gwDo(ui, "POST", gwHost, "/api/login", `{"user":"alice","password":"wrong"}`, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d", rec.Code)
	}
	if rec := gwDo(ui, "POST", gwHost, "/api/login", `{"password":"secret"}`, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("no user name: %d", rec.Code)
	}
	rec := gwDo(ui, "POST", gwHost, "/api/login", `{"user":"alice","password":"secret"}`, "")
	tok := gwCookie(rec)
	if rec.Code != http.StatusNoContent || tok == "" {
		t.Fatalf("login: %d", rec.Code)
	}
	rec = gwDo(ui, "GET", gwHost, "/api/me", "", tok)
	var me map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me["user"] != "alice" || me["preview_prefix"] != "/u/1000" || me["preview_port"] != 7434.0 {
		t.Fatalf("me %v", me)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-src https://host.example:7434;") {
		t.Errorf("CSP %q", csp)
	}
	rec = gwDo(ui, "GET", gwHost, "/api/v1/status", "", tok, "X-Jad-Preview", "1", "X-Test-UID", "1000")
	if rec.Code != http.StatusOK || rec.Body.String() != "uid 1000" {
		t.Fatalf("forward: %d %s", rec.Code, rec.Body)
	}
	out := links.last()
	if out.Header.Get("Cookie") != "" || out.Header.Get("X-Jad-Preview") != "" || out.URL.Path != "/api/v1/status" {
		t.Errorf("forwarded headers %v path %s", out.Header, out.URL.Path)
	}
	if rec := gwDo(ui, "DELETE", gwHost, "/api/session", "", tok); rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d", rec.Code)
	}
	if rec := gwDo(ui, "GET", gwHost, "/api/v1/status", "", tok); rec.Code != http.StatusUnauthorized {
		t.Errorf("after logout: %d", rec.Code)
	}
}

func TestGatewayChecksHostAndOrigin(t *testing.T) {
	ui, pv, _, _ := gatewayFixture(t)
	if rec := gwDo(ui, "GET", "evil.example:7433", "/", "", ""); rec.Code != http.StatusMisdirectedRequest {
		t.Errorf("another host: %d", rec.Code)
	}
	if rec := gwDo(ui, "GET", "host.example:7434", "/", "", ""); rec.Code != http.StatusMisdirectedRequest {
		t.Errorf("another port: %d", rec.Code)
	}
	if rec := gwDo(pv, "GET", "evil.example:7434", "/u/1000/t/a.md", "", ""); rec.Code != http.StatusMisdirectedRequest {
		t.Errorf("preview of another host: %d", rec.Code)
	}
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"user":"alice","password":"secret"}`))
	r.Host = gwHost
	r.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	ui.ServeHTTP(rec, r)
	if rec.Code != http.StatusForbidden {
		t.Errorf("another origin: %d", rec.Code)
	}
	if rec := gwDo(ui, "GET", gwHost, "/", "", ""); rec.Code != http.StatusOK {
		t.Errorf("static: %d", rec.Code)
	}
}

func TestGatewayPreviews(t *testing.T) {
	_, pv, links, _ := gatewayFixture(t)
	rec := gwDo(pv, "GET", "host.example:7434", "/u/1000/tok/docs/a.md", "", "secret-cookie")
	if rec.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	out := links.last()
	if out.URL.Path != "/tok/docs/a.md" || out.Header.Get("X-Jad-Preview") != "1" || out.Header.Get("Cookie") != "" {
		t.Errorf("path %s headers %v", out.URL.Path, out.Header)
	}
	for _, p := range []string{"/u/1001/tok/a.md", "/u/01000/tok/a.md", "/u/0/tok/a.md", "/tok/a.md"} {
		if rec := gwDo(pv, "GET", "host.example:7434", p, "", ""); rec.Code == http.StatusOK {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}

func TestLinkedNeedsNoCookie(t *testing.T) {
	e := newTest(t)
	h := Linked(Options{Daemon: e.d})
	for path, want := range map[string]int{"/api/v1/status": http.StatusOK, "/api/me": http.StatusNotFound, "/api/login": http.StatusNotFound} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
}
