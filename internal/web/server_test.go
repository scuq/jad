package web

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/scuq/jad/internal/auth"
	"github.com/scuq/jad/internal/daemon"
	"github.com/scuq/jad/internal/folder"
	"github.com/scuq/jad/internal/guest"
	"github.com/scuq/jad/internal/paths"
	"github.com/scuq/jad/internal/podman"
	"github.com/scuq/jad/internal/realtime"
)

type refused struct{ account bool }

func (refused) Error() string          { return "refused" }
func (r refused) AccountRefused() bool { return r.account }

type tenv struct {
	srv    *httptest.Server
	d      *daemon.Daemon
	p      paths.Paths
	store  *auth.Store
	host   string
	origin string
	repo   string
}

func newTest(t *testing.T) *tenv {
	t.Helper()
	base := t.TempDir()
	p := paths.Paths{
		State: filepath.Join(base, "state"), Runtime: filepath.Join(base, "run"),
		Config: filepath.Join(base, "cfg"), Home: filepath.Join(base, "home"),
	}
	repo := filepath.Join(p.Home, "proj")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(repo, ".git", "config"), nil, 0o644)
	rt := podman.NewFake()
	rt.Pid = os.Getpid()
	var d *daemon.Daemon
	hub := realtime.New(func(ctx context.Context, topic string) (any, error) { return d.Snapshot(ctx, topic) }, nil)
	d, err := daemon.New(daemon.Options{Paths: p, Runtime: rt, SessionDir: repo, OnChange: hub.Changed, Mounter: folder.NewFake()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go hub.Run(ctx)

	srv := httptest.NewUnstartedServer(nil)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	store := auth.NewStore()
	files := fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><title>t</title>")},
		"assets/app-1.js":      {Data: []byte("x")},
		"manifest.webmanifest": {Data: []byte(`{"name":"jad"}`)},
		"sw.js":                {Data: []byte("// worker")},
	}
	srv.Config.Handler = New(Options{
		Daemon: d, Hub: hub, Sessions: store, Limiter: auth.NewLimiter(),
		Login: func(pw []byte) error {
			switch string(pw) {
			case "right":
				return nil
			case "expired":
				return refused{account: true}
			}
			return refused{}
		},
		User: "alice", Port: port, Files: files,
	})
	srv.Start()
	t.Cleanup(store.Close)
	t.Cleanup(srv.Close)
	host := "127.0.0.1:" + strconv.Itoa(port)
	return &tenv{srv: srv, d: d, p: p, store: store, host: host, origin: "https://" + host, repo: repo}
}

// do sends a request. hdr overrides the default Origin; an empty value
// removes it.
func (e *tenv) do(t *testing.T, method, path, body, cookie string, hdr map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", e.origin)
	req.Header.Set("Content-Type", "application/json")
	if cookie != "" {
		req.Header.Set("Cookie", auth.CookieName+"="+cookie)
	}
	for k, v := range hdr {
		if k == "Host" {
			req.Host = v
		} else if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func cookieOf(t *testing.T, resp *http.Response) string {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == auth.CookieName && c.Value != "" {
			return c.Value
		}
	}
	t.Fatalf("no session cookie in %v", resp.Header.Values("Set-Cookie"))
	return ""
}

func (e *tenv) login(t *testing.T) string {
	t.Helper()
	resp := e.do(t, "POST", "/api/login", `{"password":"right"}`, "", nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("login: %s", resp.Status)
	}
	return cookieOf(t, resp)
}

func TestHostOriginHeadersAndFiles(t *testing.T) {
	e := newTest(t)
	if r := e.do(t, "GET", "/", "", "", map[string]string{"Host": "rebind.example:" + strings.Split(e.host, ":")[1]}); r.StatusCode != http.StatusMisdirectedRequest {
		t.Errorf("other Host: %s", r.Status)
	}
	if r := e.do(t, "POST", "/api/login", `{"password":"right"}`, "", map[string]string{"Origin": "https://evil.example"}); r.StatusCode != http.StatusForbidden {
		t.Errorf("other Origin: %s", r.Status)
	}
	if r := e.do(t, "POST", "/api/login", `{"password":"right"}`, "", map[string]string{"Origin": ""}); r.StatusCode != http.StatusForbidden {
		t.Errorf("no Origin: %s", r.Status)
	}
	r := e.do(t, "GET", "/", "", "", map[string]string{"Origin": ""})
	if r.StatusCode != http.StatusOK || r.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("index: %s %q", r.Status, r.Header.Get("Cache-Control"))
	}
	csp := r.Header.Get("Content-Security-Policy")
	for _, want := range []string{"script-src 'self';", "frame-ancestors 'none'", "style-src 'self';"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q has no %q", csp, want)
		}
	}
	port, _ := strconv.Atoi(e.host[strings.LastIndex(e.host, ":")+1:])
	if !strings.Contains(csp, fmt.Sprintf("frame-src https://127.0.0.1:%d https://localhost:%d;", port+1, port+1)) {
		t.Errorf("CSP %q does not limit frames to the preview origin", csp)
	}
	if strings.Contains(csp, "unsafe-eval") || r.Header.Get("X-Frame-Options") != "DENY" {
		t.Errorf("headers %v", r.Header)
	}
	if r := e.do(t, "GET", "/assets/app-1.js", "", "", nil); !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("asset cache %q", r.Header.Get("Cache-Control"))
	}
	if r := e.do(t, "GET", "/manifest.webmanifest", "", "", nil); r.Header.Get("Content-Type") != "application/manifest+json" {
		t.Errorf("manifest type %q", r.Header.Get("Content-Type"))
	}
	// A cached worker would keep an old build alive: the browser must ask
	// the server each time.
	if r := e.do(t, "GET", "/sw.js", "", "", nil); r.StatusCode != http.StatusOK || r.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("worker: %s %q", r.Status, r.Header.Get("Cache-Control"))
	}
	if r := e.do(t, "GET", "/repo/abc", "", "", nil); r.StatusCode != http.StatusOK {
		t.Errorf("client route: %s", r.Status)
	}
	if r := e.do(t, "GET", "/missing.js", "", "", nil); r.StatusCode != http.StatusNotFound {
		t.Errorf("missing file: %s", r.Status)
	}
}

func TestPasswordLoginSessionAndLogout(t *testing.T) {
	e := newTest(t)
	if r := e.do(t, "GET", "/api/v1/status", "", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("API without login: %s", r.Status)
	}
	if r := e.do(t, "POST", "/api/login", `{"password":"wrong"}`, "", nil); r.StatusCode != http.StatusUnauthorized || len(r.Cookies()) != 0 {
		t.Fatalf("wrong password: %s %v", r.Status, r.Cookies())
	}
	if r := e.do(t, "POST", "/api/login", `{"password":"expired"}`, "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("refused account: %s", r.Status)
	}
	resp := e.do(t, "POST", "/api/login", `{"password":"right"}`, "", nil)
	for _, want := range []string{"HttpOnly", "Secure", "SameSite=Strict", "Path=/"} {
		if !strings.Contains(resp.Header.Get("Set-Cookie"), want) {
			t.Errorf("cookie has no %s", want)
		}
	}
	token := cookieOf(t, resp)
	r := e.do(t, "GET", "/api/me", "", token, nil)
	var me struct {
		User string `json:"user"`
	}
	_ = json.NewDecoder(r.Body).Decode(&me)
	if r.StatusCode != http.StatusOK || me.User != "alice" {
		t.Fatalf("me: %s %+v", r.Status, me)
	}
	if r := e.do(t, "GET", "/api/v1/status", "", token, nil); r.StatusCode != http.StatusOK {
		t.Fatalf("API after login: %s", r.Status)
	}
	if r := e.do(t, "POST", "/api/v1/repos", `{"path":"`+e.repo+`"}`, token, nil); r.StatusCode != http.StatusCreated {
		t.Fatalf("add repo: %s", r.Status)
	}
	if r := e.do(t, "POST", "/api/v1/repos", `{"path":"`+e.repo+`"}`, token, map[string]string{"Origin": "https://evil.example"}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("API from another origin: %s", r.Status)
	}
	e.do(t, "DELETE", "/api/session", "", token, nil)
	r = e.do(t, "GET", "/api/me", "", token, nil)
	var out struct {
		Password *bool `json:"password"`
	}
	_ = json.NewDecoder(r.Body).Decode(&out)
	if r.StatusCode != http.StatusUnauthorized || out.Password == nil || !*out.Password {
		t.Fatalf("me after logout: %s, password %v", r.Status, out.Password)
	}
}

func TestLoginRateLimit(t *testing.T) {
	e := newTest(t)
	for i := range 6 {
		if r := e.do(t, "POST", "/api/login", `{"password":"wrong"}`, "", nil); r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("failure %d: %s", i+1, r.Status)
		}
	}
	r := e.do(t, "POST", "/api/login", `{"password":"right"}`, "", nil)
	if r.StatusCode != http.StatusTooManyRequests || r.Header.Get("Retry-After") == "" {
		t.Fatalf("blocked login: %s", r.Status)
	}
}

func TestTicketWorksOneTime(t *testing.T) {
	e := newTest(t)
	rec := httptest.NewRecorder()
	TicketHandler(e.store, 7433, nil).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/login-ticket", nil))
	var out struct{ Ticket, URL string }
	_ = json.NewDecoder(rec.Body).Decode(&out)
	if !strings.HasPrefix(out.URL, "https://127.0.0.1:7433/#ticket=") || !strings.HasSuffix(out.URL, out.Ticket) {
		t.Fatalf("ticket answer %+v", out)
	}
	body := `{"ticket":"` + out.Ticket + `"}`
	r := e.do(t, "POST", "/api/session", body, "", nil)
	if r.StatusCode != http.StatusNoContent {
		t.Fatalf("redeem: %s", r.Status)
	}
	cookieOf(t, r)
	if r := e.do(t, "POST", "/api/session", body, "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("second redeem: %s", r.Status)
	}
}

func (e *tenv) dial(t *testing.T, path, token string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h := http.Header{}
	h.Set("Origin", e.origin)
	if token != "" {
		h.Set("Cookie", auth.CookieName+"="+token)
	}
	c, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(e.srv.URL, "http")+path, &websocket.DialOptions{HTTPHeader: h})
	if token == "" {
		if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("socket without login: %v %v", resp, err)
		}
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	return c
}

func TestEventSocket(t *testing.T) {
	e := newTest(t)
	e.dial(t, "/ws", "")
	token := e.login(t)
	c := e.dial(t, "/ws", token)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = wsjson.Write(ctx, c, map[string]string{"type": "sub", "topic": daemon.TopicRepos})
	var first realtime.Envelope
	if err := wsjson.Read(ctx, c, &first); err != nil || first.Type != "snapshot" {
		t.Fatalf("first snapshot %+v %v", first, err)
	}
	if _, _, err := e.d.AddRepo(e.repo); err != nil {
		t.Fatal(err)
	}
	var second struct {
		Seq  uint64 `json:"seq"`
		Data []struct {
			Path string `json:"path"`
		} `json:"data"`
	}
	if err := wsjson.Read(ctx, c, &second); err != nil || len(second.Data) != 1 || second.Seq <= first.Seq {
		t.Fatalf("snapshot after add %+v %v", second, err)
	}

	// A logout closes the socket of the session.
	e.do(t, "DELETE", "/api/session", "", token, nil)
	if _, _, err := c.Read(ctx); err == nil {
		t.Fatal("the socket stays open after the logout")
	}
}

// readTerm reads the terminal socket until the output of ch holds want.
func readTerm(t *testing.T, c *websocket.Conn, ch uint32, want string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var out bytes.Buffer
	var ops []string
	for !strings.Contains(out.String(), want) {
		typ, data, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("no %q in %q (ops %v): %v", want, out.String(), ops, err)
		}
		if typ == websocket.MessageText {
			var m termMsg
			_ = json.Unmarshal(data, &m)
			ops = append(ops, m.Op+m.Error)
			continue
		}
		if binary.BigEndian.Uint32(data) == ch {
			out.Write(data[4:])
		}
	}
	return ops
}

func TestTermSocket(t *testing.T) {
	e := newTest(t)
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	g := guest.New(guest.Config{CtlSocket: filepath.Join(e.p.Instance(r.ID), "ctl.sock")})
	go func() { _ = g.Run() }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, _ := e.d.StatusOf(ctx, r.ID)
		if st.Guest.Connected {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the guest does not connect")
		}
		time.Sleep(20 * time.Millisecond)
	}
	info, err := e.d.StartSession(ctx, r.ID, "shell", 80, 24, "")
	if err != nil {
		t.Fatal(err)
	}

	token := e.login(t)
	e.dial(t, "/ws/term", "")
	c := e.dial(t, "/ws/term", token)
	attach, _ := json.Marshal(termMsg{Op: "attach", Ch: 7, Repo: r.ID, Session: info.ID, Cols: 100, Rows: 30})
	if err := c.Write(ctx, websocket.MessageText, attach); err != nil {
		t.Fatal(err)
	}
	input := append(binary.BigEndian.AppendUint32(nil, 7), "echo hi-$((40+2))\n"...)
	if err := c.Write(ctx, websocket.MessageBinary, input); err != nil {
		t.Fatal(err)
	}
	if ops := readTerm(t, c, 7, "hi-42"); len(ops) == 0 || ops[0] != "attached" {
		t.Fatalf("ops %v", ops)
	}
	c.CloseNow()

	// A second socket gets the output from the buffer of the daemon.
	c2 := e.dial(t, "/ws/term", token)
	if err := c2.Write(ctx, websocket.MessageText, attach); err != nil {
		t.Fatal(err)
	}
	readTerm(t, c2, 7, "hi-42")
	bad, _ := json.Marshal(termMsg{Op: "attach", Ch: 8, Repo: r.ID, Session: 999})
	_ = c2.Write(ctx, websocket.MessageText, bad)
	rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for {
		typ, data, err := c2.Read(rctx)
		if err != nil {
			t.Fatal(err)
		}
		var m termMsg
		if typ == websocket.MessageText && json.Unmarshal(data, &m) == nil && m.Ch == 8 {
			if m.Op != "error" {
				t.Fatalf("unknown session gave %+v", m)
			}
			break
		}
	}
}
