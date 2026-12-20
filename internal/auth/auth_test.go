package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func withCookie(token string) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Cookie", "theme=dark; "+CookieName+"="+token+"; other=1")
	return r
}

func TestTicketGivesOneSessionOneTime(t *testing.T) {
	st := NewStore()
	ticket := st.Ticket()
	if len(ticket) != 64 {
		t.Fatalf("ticket length %d", len(ticket))
	}
	token, ok := st.Redeem(ticket)
	if !ok || token == ticket {
		t.Fatalf("Redeem = %q, %v", token, ok)
	}
	if _, ok := st.Redeem(ticket); ok {
		t.Fatal("a ticket works one time only")
	}
	if _, ok := st.Redeem(strings.Repeat("0", 64)); ok {
		t.Fatal("an unknown ticket works")
	}
	s, ok := st.Lookup(withCookie(token))
	if !ok {
		t.Fatal("no session for the token")
	}
	st.Remove(withCookie(token))
	if _, ok := st.Lookup(withCookie(token)); ok {
		t.Fatal("the session stays after Remove")
	}
	select {
	case <-s.Done():
	default:
		t.Fatal("Remove does not close Done")
	}
}

func TestExpiry(t *testing.T) {
	st := NewStore()
	now := time.Now()
	st.now = func() time.Time { return now }
	ticket := st.Ticket()
	token := st.NewSession()
	now = now.Add(SessionLifetime)
	if _, ok := st.Redeem(ticket); ok {
		t.Fatal("an expired ticket works")
	}
	if _, ok := st.Lookup(withCookie(token)); ok {
		t.Fatal("an expired session works")
	}
}

func TestCloseEndsAllSessions(t *testing.T) {
	st := NewStore()
	token := st.NewSession()
	s, _ := st.Lookup(withCookie(token))
	st.Close()
	<-s.Done()
	if _, ok := st.Lookup(withCookie(token)); ok {
		t.Fatal("a session stays after Close")
	}
}

func TestCookieAttributes(t *testing.T) {
	w := httptest.NewRecorder()
	SetCookie(w, "abc")
	v := w.Header().Get("Set-Cookie")
	for _, want := range []string{CookieName + "=abc", "Path=/", "Secure", "HttpOnly", "SameSite=Strict"} {
		if !strings.Contains(v, want) {
			t.Errorf("%q has no %q", v, want)
		}
	}
	if strings.Contains(v, "Domain") || strings.Contains(v, "Max-Age") {
		t.Errorf("%q has a domain or a Max-Age", v)
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter()
	now := time.Now()
	l.now = func() time.Time { return now }
	for range 5 {
		l.Failed()
	}
	if l.Blocked() != 0 {
		t.Fatal("blocked after 5 failures")
	}
	l.Failed()
	if got := l.Blocked(); got != 30*time.Second {
		t.Fatalf("first block %v", got)
	}
	l.Failed()
	if got := l.Blocked(); got != time.Minute {
		t.Fatalf("second block %v", got)
	}
	for range 40 {
		l.Failed()
	}
	if got := l.Blocked(); got != 15*time.Minute {
		t.Fatalf("longest block %v", got)
	}
	l.Succeeded()
	if l.Blocked() != 0 {
		t.Fatal("blocked after a success")
	}
	l.Failed()
	now = now.Add(2 * time.Hour)
	for range 5 {
		l.Failed()
	}
	if l.Blocked() != 0 {
		t.Fatal("an old failure counts after one hour")
	}
}

func TestTicketKeepsTheOwner(t *testing.T) {
	st := NewStore()
	owner := Owner{UID: 1000, User: "alice"}
	tok, ok := st.Redeem(st.TicketFor(owner))
	if !ok {
		t.Fatal("redeem")
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: CookieName, Value: tok})
	s, ok := st.Lookup(r)
	if !ok || s.Owner != owner {
		t.Fatalf("owner %+v", s)
	}
}

func TestLimitersCountEachKey(t *testing.T) {
	ls := NewLimiters()
	for range 5 {
		ls.Failed("addr a", "user alice")
	}
	if ls.Blocked("addr a") != 0 {
		t.Fatal("blocked after the free failures")
	}
	ls.Failed("addr a", "user alice")
	if ls.Blocked("addr b", "user alice") == 0 || ls.Blocked("addr a", "user bob") == 0 {
		t.Fatal("not blocked")
	}
	if ls.Blocked("addr b", "user bob") != 0 {
		t.Fatal("another key is blocked")
	}
	ls.Succeeded("user alice")
	if ls.Blocked("user alice") != 0 || ls.Blocked("addr a") == 0 {
		t.Fatal("a success clears only its key")
	}
}

func TestLimitersFullTableSharesOneCounter(t *testing.T) {
	ls := NewLimiters()
	for i := range maxKeys {
		ls.Failed(fmt.Sprint("addr ", i))
	}
	for range 6 {
		ls.Failed("addr new")
	}
	if ls.Blocked("addr other") == 0 {
		t.Fatal("a new key in a full table is not blocked by the shared counter")
	}
}
