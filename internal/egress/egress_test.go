package egress

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// publicAddr is a documentation address (RFC 5737) that the address check
// lets through. The test Dial sends every connection to a local server.
var publicAddr = netip.MustParseAddr("203.0.113.7")

type world struct {
	m        *Manager
	sock     string
	upstream string // address of the local server behind every dial
	addrs    map[string][]netip.Addr
	dir      string
}

func newWorld(t *testing.T, upstream string) *world {
	t.Helper()
	dir := t.TempDir()
	w := &world{upstream: upstream, dir: dir, addrs: map[string][]netip.Addr{}}
	_ = os.WriteFile(filepath.Join(dir, "default.txt"), []byte("allowed.example:443\n.suffix.example:*\n"), 0o600)
	w.m = w.open(t)
	w.sock = filepath.Join(dir, "egress.sock")
	ln, err := w.m.Serve("repo1", w.sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close(); w.m.Close() })
	return w
}

func (w *world) open(t *testing.T) *Manager {
	t.Helper()
	m, err := New(Options{
		StatePath:    filepath.Join(w.dir, "egress.json"),
		DefaultsPath: filepath.Join(w.dir, "default.txt"),
		AskTimeout:   300 * time.Millisecond,
		Resolve: func(_ context.Context, host string) ([]netip.Addr, error) {
			if a, ok := w.addrs[host]; ok {
				return a, nil
			}
			return []netip.Addr{publicAddr}, nil
		},
		Dial: func(ctx context.Context, _ netip.AddrPort) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", w.upstream)
		},
		LocalAddrs: func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("198.51.100.1")} },
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// connect sends CONNECT through the proxy socket and returns the status
// code and, for 200, the tunnel.
func (w *world) connect(t *testing.T, target string) (int, net.Conn, *bufio.Reader) {
	t.Helper()
	c, err := net.Dial("unix", w.sock)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		c.Close()
		return resp.StatusCode, nil, nil
	}
	return resp.StatusCode, c, br
}

// echoServer answers each line with the same line.
func echoServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	return ln.Addr().String()
}

func roundTrip(t *testing.T, c net.Conn, br *bufio.Reader, line string) {
	t.Helper()
	fmt.Fprintln(c, line)
	got, err := br.ReadString('\n')
	if err != nil || got != line+"\n" {
		t.Fatalf("echo = %q, %v", got, err)
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestDefaultRuleAllows(t *testing.T) {
	w := newWorld(t, echoServer(t))
	code, c, br := w.connect(t, "allowed.example:443")
	if code != 200 {
		t.Fatalf("code = %d", code)
	}
	defer c.Close()
	roundTrip(t, c, br, "hello")
	if code, _, _ := w.connect(t, "allowed.example:22"); code != 403 {
		t.Fatalf("other port: code = %d", code)
	}
	if code, c, _ := w.connect(t, "a.b.suffix.example:8443"); code != 200 {
		t.Fatalf("suffix rule: code = %d", code)
	} else {
		c.Close()
	}
	log := w.m.Log("repo1")
	if len(log) != 3 || !log[0].Allowed || log[1].Allowed {
		t.Fatalf("log = %+v", log)
	}
}

func TestAskAllowDenyTimeout(t *testing.T) {
	w := newWorld(t, echoServer(t))

	// No answer: refused after the ask timeout.
	if code, _, _ := w.connect(t, "unknown.example:443"); code != 403 {
		t.Fatalf("no answer: code = %d", code)
	}

	// Allow while the connection waits.
	go func() {
		waitFor(t, "request", func() bool { return len(w.m.Requests()) == 1 })
		r := w.m.Requests()[0]
		if r.Host != "asked.example" || r.Port != 443 {
			t.Errorf("request = %+v", r)
		}
		if _, err := w.m.Answer(r.ID, true, "5m"); err != nil {
			t.Error(err)
		}
	}()
	code, c, br := w.connect(t, "asked.example:443")
	if code != 200 {
		t.Fatalf("allowed: code = %d", code)
	}
	roundTrip(t, c, br, "x")
	c.Close()
	if rules := w.m.Rules("repo1"); len(rules) != 3 || rules[2].Source != "request" || rules[2].Until.IsZero() {
		t.Fatalf("rules = %+v", rules)
	}
	if len(w.m.Rules("repo2")) != 2 {
		t.Fatal("a rule of repo1 shows for repo2")
	}

	// Deny: refused, and a new try is refused without a new request.
	go func() {
		waitFor(t, "request", func() bool { return len(w.m.Requests()) == 1 })
		_, _ = w.m.Answer(w.m.Requests()[0].ID, false, "")
	}()
	if code, _, _ := w.connect(t, "denied.example:443"); code != 403 {
		t.Fatalf("denied: code = %d", code)
	}
	start := time.Now()
	if code, _, _ := w.connect(t, "denied.example:443"); code != 403 || time.Since(start) > 100*time.Millisecond {
		t.Fatalf("second try: code = %d after %s", code, time.Since(start))
	}
}

func TestExtendOpenCountAndDeadline(t *testing.T) {
	w := newWorld(t, echoServer(t))
	r, err := w.m.Allow("repo1", "ext.example", "5m", false)
	if err != nil {
		t.Fatal(err)
	}
	code, c, br := w.connect(t, "ext.example:443")
	if code != 200 {
		t.Fatalf("code = %d", code)
	}
	defer c.Close()
	open := func(repo, id string) int {
		for _, x := range w.m.Rules(repo) {
			if x.ID == id {
				return x.Open
			}
		}
		return -1
	}
	waitFor(t, "open count", func() bool { return open("repo1", r.ID) == 1 })

	if _, err := w.m.Extend("repo2", r.ID, "1h"); err != ErrNoRule {
		t.Fatalf("extend from another repo: %v", err)
	}
	if _, err := w.m.Extend("repo1", "default-1", "1h"); err != ErrNoRule {
		t.Fatalf("extend a default rule: %v", err)
	}
	if _, err := w.m.Extend("repo1", r.ID, "forever"); err == nil {
		t.Fatal("a bad lifetime works")
	}
	x, err := w.m.Extend("repo1", r.ID, "1h")
	if err != nil || x.Until.Sub(r.Until) < 50*time.Minute {
		t.Fatalf("extend: %+v %v", x, err)
	}
	roundTrip(t, c, br, "still open")
	c.Close()
	waitFor(t, "closed count", func() bool { return open("repo1", r.ID) == 0 })

	go func() { _, _, _ = w.connect(t, "wait.example:443") }()
	waitFor(t, "request", func() bool { return len(w.m.Requests()) == 1 })
	q := w.m.Requests()[0]
	if q.Deadline.Sub(q.First) != w.m.opt.AskTimeout {
		t.Fatalf("deadline %v after first %v", q.Deadline, q.First)
	}
	_, _ = w.m.Answer(q.ID, false, "")
}

func TestAddressChecks(t *testing.T) {
	w := newWorld(t, echoServer(t))
	w.addrs["lan.example"] = []netip.Addr{netip.MustParseAddr("192.168.1.10")}
	w.addrs["self.example"] = []netip.Addr{netip.MustParseAddr("198.51.100.1")}
	w.addrs["loop.example"] = []netip.Addr{netip.MustParseAddr("127.0.0.1")}
	for _, target := range []string{"lan.example", "self.example", "loop.example", "127.0.0.1", "[::1]", "169.254.169.254", "100.64.0.1"} {
		if _, err := w.m.Allow("repo1", target+":443", "5m", false); err != nil {
			t.Fatal(err)
		}
		if code, _, _ := w.connect(t, target+":443"); code != 403 {
			t.Errorf("%s: code = %d, want 403", target, code)
		}
	}
	// A private rule opens the LAN, never loopback or the host itself.
	for target, want := range map[string]int{"lan.example": 200, "self.example": 403, "loop.example": 403} {
		if _, err := w.m.Allow("repo1", target+":8080", "5m", true); err != nil {
			t.Fatal(err)
		}
		code, c, _ := w.connect(t, target+":8080")
		if c != nil {
			c.Close()
		}
		if code != want {
			t.Errorf("private %s: code = %d, want %d", target, code, want)
		}
	}
}

func TestExpiryAndRevokeCloseTunnels(t *testing.T) {
	w := newWorld(t, echoServer(t))
	// A rule with a short end, made directly: the lifetimes start at 5 m.
	w.m.mu.Lock()
	r, _ := w.m.addLocked("repo1", "short.example", 443, "5m", false, "user")
	r.Until = time.Now().Add(300 * time.Millisecond)
	w.m.rules[r.ID] = r
	w.m.scheduleLocked()
	w.m.mu.Unlock()

	code, c, br := w.connect(t, "short.example:443")
	if code != 200 {
		t.Fatalf("code = %d", code)
	}
	roundTrip(t, c, br, "before")
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := br.ReadByte(); err == nil {
		t.Fatal("the tunnel is open after the end of its rule")
	}
	c.Close()
	if code, _, _ := w.connect(t, "short.example:443"); code != 403 {
		t.Fatalf("after expiry: code = %d", code)
	}

	r2, _ := w.m.Allow("repo1", "rev.example", "1h", false)
	code, c, br = w.connect(t, "rev.example:443")
	if code != 200 {
		t.Fatalf("code = %d", code)
	}
	if err := w.m.Revoke("repo2", r2.ID); err != ErrNoRule {
		t.Fatalf("revoke from another repo: %v", err)
	}
	if err := w.m.Revoke("repo1", r2.ID); err != nil {
		t.Fatal(err)
	}
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := br.ReadByte(); err == nil {
		t.Fatal("the tunnel is open after the revoke")
	}
	c.Close()
}

func TestPlainHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(rw, "path=%s proxyauth=%q", r.URL.Path, r.Header.Get("Proxy-Authorization"))
	}))
	defer srv.Close()
	w := newWorld(t, strings.TrimPrefix(srv.URL, "http://"))
	if _, err := w.m.Allow("repo1", "web.example:80", "15m", false); err != nil {
		t.Fatal(err)
	}
	c, _ := net.Dial("unix", w.sock)
	defer c.Close()
	fmt.Fprint(c, "GET http://web.example/a/b HTTP/1.1\r\nHost: web.example\r\nProxy-Authorization: x\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != `path=/a/b proxyauth=""` {
		t.Fatalf("%d %q", resp.StatusCode, body)
	}
}

func TestPersistence(t *testing.T) {
	w := newWorld(t, echoServer(t))
	perm, _ := w.m.Allow("repo1", "perm.example", "permanent", false)
	stop, _ := w.m.Allow("repo1", "stop.example", "stop", false)
	stopOther, _ := w.m.Allow("repo2", "stop.example", "stop", false)
	w.m.mu.Lock()
	r, _ := w.m.addLocked("repo1", "old.example", 443, "5m", false, "user")
	r.Until = time.Now().Add(-time.Second)
	w.m.rules[r.ID] = r
	_ = w.m.saveLocked()
	w.m.mu.Unlock()
	w.m.Close()

	m2 := w.open(t)
	defer m2.Close()
	m2.KeepStopRules(map[string]bool{"repo1": true})
	ids := map[string]bool{}
	for _, r := range append(m2.Rules("repo1"), m2.Rules("repo2")...) {
		ids[r.ID] = true
	}
	if !ids[perm.ID] || !ids[stop.ID] || ids[stopOther.ID] || ids[r.ID] {
		t.Fatalf("after reload: %v", ids)
	}
	m2.EndRepo("repo1")
	for _, r := range m2.Rules("repo1") {
		if r.ID == stop.ID {
			t.Fatal("EndRepo kept the stop rule")
		}
	}
	st, _ := os.Stat(filepath.Join(w.dir, "egress.json"))
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", st.Mode().Perm())
	}
}

func TestParseTarget(t *testing.T) {
	for in, want := range map[string]string{
		"Example.COM":      "example.com:443",
		"example.com.:22":  "example.com:22",
		".example.com:*":   ".example.com:0",
		"[2001:db8::1]:80": "2001:db8::1:80",
		"2001:db8::1":      "2001:db8::1:443",
		"10.0.0.1:5432":    "10.0.0.1:5432",
	} {
		h, p, err := ParseTarget(in)
		if err != nil || fmt.Sprintf("%s:%d", h, p) != want {
			t.Errorf("ParseTarget(%q) = %s:%d, %v; want %s", in, h, p, err, want)
		}
	}
	for _, bad := range []string{"", "a..b", "-a.com", "a b.com", "a.com:0", "a.com:70000", "a.com:x", "a/b"} {
		if _, _, err := ParseTarget(bad); err == nil {
			t.Errorf("ParseTarget(%q) gave no error", bad)
		}
	}
}

func TestRulesForAllRepos(t *testing.T) {
	w := newWorld(t, echoServer(t))
	sock2 := filepath.Join(w.dir, "egress2.sock")
	ln, err := w.m.Serve("repo2", sock2)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	via := func(sock, target string) int {
		c, err := net.Dial("unix", sock)
		if err != nil {
			return 0
		}
		defer c.Close()
		fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
		resp, err := http.ReadResponse(bufio.NewReader(c), nil)
		if err != nil {
			return 0
		}
		return resp.StatusCode
	}

	// A rule for all repos has no stop: no container ends it.
	if _, err := w.m.Allow(AllRepos, "x.example", "stop", false); err == nil {
		t.Fatal("a rule for all repos took the lifetime stop")
	}

	// One answer for all repos lets both waiting repos through.
	codes := make(chan int, 2)
	go func() { codes <- via(w.sock, "shared.example:443") }()
	go func() { codes <- via(sock2, "shared.example:443") }()
	waitFor(t, "two requests", func() bool { return len(w.m.Requests()) == 2 })
	if _, err := w.m.AnswerAll(w.m.Requests()[0].ID, "stop"); err == nil {
		t.Fatal("AnswerAll took the lifetime stop")
	}
	r, err := w.m.AnswerAll(w.m.Requests()[0].ID, "5m")
	if err != nil || r.Repo != AllRepos {
		t.Fatalf("AnswerAll = %+v, %v", r, err)
	}
	for range 2 {
		if code := <-codes; code != 200 {
			t.Fatalf("a waiting repo: code = %d", code)
		}
	}
	if len(w.m.Requests()) != 0 {
		t.Fatalf("requests left: %+v", w.m.Requests())
	}
	// Each repo sees the rule, and a third repo uses it with no request.
	for _, repo := range []string{"repo1", "repo2", "repo3"} {
		if !slicesHas(w.m.Rules(repo), r.ID) {
			t.Errorf("%s does not list the rule for all repos", repo)
		}
	}
	if rules := w.m.Rules(AllRepos); len(rules) != 3 || rules[2].ID != r.ID {
		t.Fatalf("Rules(AllRepos) = %+v", rules)
	}
	// A repo cannot revoke it from its own list.
	if err := w.m.Revoke("repo1", r.ID); err == nil {
		t.Fatal("repo1 revoked a rule for all repos")
	}

	// Share: a rule of repo1 becomes a rule for all repos, and repo2 uses it.
	own, err := w.m.Allow("repo1", "own.example", "1h", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.m.Share("repo2", own.ID); err == nil {
		t.Fatal("repo2 shared a rule of repo1")
	}
	stop, _ := w.m.Allow("repo1", "stop.example", "stop", false)
	if _, err := w.m.Share("repo1", stop.ID); err == nil {
		t.Fatal("a rule that ends at the stop became a rule for all repos")
	}
	if sh, err := w.m.Share("repo1", own.ID); err != nil || sh.Repo != AllRepos || !sh.Until.Equal(own.Until) {
		t.Fatalf("Share = %+v, %v", sh, err)
	}
	if code := via(sock2, "own.example:443"); code != 200 {
		t.Fatalf("repo2 after the share: code = %d", code)
	}
	// The revoke for all repos ends it for each repo, and survives a restart.
	if err := w.m.Revoke(AllRepos, r.ID); err != nil {
		t.Fatal(err)
	}
	if code := via(sock2, "shared.example:443"); code != 403 {
		t.Fatalf("after the revoke: code = %d", code)
	}
	m2 := w.open(t)
	defer m2.Close()
	if !slicesHas(m2.Rules("repo9"), own.ID) || slicesHas(m2.Rules("repo9"), r.ID) {
		t.Fatalf("after a restart: %+v", m2.Rules("repo9"))
	}
}

func slicesHas(rules []Rule, id string) bool {
	for _, r := range rules {
		if r.ID == id {
			return true
		}
	}
	return false
}
