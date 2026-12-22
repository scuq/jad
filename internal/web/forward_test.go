package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/scuq/jad/internal/auth"
)

func TestGatewayForwards(t *testing.T) {
	links := &fakeLinks{up: map[int]bool{1000: true}}
	st := auth.NewStore()
	h := GatewayForwards(GatewayOptions{Sessions: st, Links: links, Port: 7433,
		Host: func(h string) bool { return h == "host.example" }})
	tok := st.NewSessionFor(auth.Owner{UID: 1000, User: "alice"})
	const host = "host.example:7435"
	do := func(path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = host
		r.Header.Set("X-Jad-Forward", "other.1")
		for _, c := range cookies {
			r.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	sess := &http.Cookie{Name: auth.CookieName, Value: tok}
	if rec := do("/_jad/open/abc/5173"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without a session: %d", rec.Code)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "evil.example:7435"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusMisdirectedRequest {
		t.Fatalf("another host: %d", rec.Code)
	}
	if rec := do("/_jad/open/ABC/5173", sess); rec.Code != http.StatusNotFound {
		t.Fatalf("a bad repo ID: %d", rec.Code)
	}
	if rec := do("/", sess); rec.Code != http.StatusNotFound {
		t.Fatalf("without a forward cookie: %d", rec.Code)
	}
	rec = do("/_jad/open/abc/5173", sess)
	var fwd *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == fwdCookie {
			fwd = c
		}
	}
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" || fwd == nil || fwd.Value != "abc.5173" || !fwd.HttpOnly || !fwd.Secure {
		t.Fatalf("open: %d %v %+v", rec.Code, rec.Header(), fwd)
	}
	rec = do("/assets/app.js", sess, fwd, &http.Cookie{Name: "app", Value: "1"})
	seen := links.last()
	if rec.Code != http.StatusOK || seen.Header.Get(ForwardHeader) != "abc.5173" || seen.Header.Get("Cookie") != "app=1" || seen.URL.Path != "/assets/app.js" {
		t.Fatalf("forward: %d %v %v", rec.Code, seen.Header, seen.URL)
	}
	if strings.Contains(seen.Header.Get("Cookie"), tok) {
		t.Fatal("the session cookie reached the dev server")
	}
}
