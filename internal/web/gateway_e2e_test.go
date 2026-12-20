package web

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/scuq/jad/internal/auth"
	gw "github.com/scuq/jad/internal/gateway"
	"github.com/scuq/jad/internal/realtime"
)

// TestGatewayEndToEnd runs the browser side, the gateway, the link, and a
// daemon in one process: a login, an API call, and a WebSocket over the
// link, and a logout that closes the WebSocket.
func TestGatewayEndToEnd(t *testing.T) {
	e := newTest(t)
	uid := os.Getuid()
	if uid == 0 {
		t.Skip("the gateway refuses root, and the CI build runs as root")
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	log := slog.New(slog.DiscardHandler)

	sock := filepath.Join(t.TempDir(), "link.sock")
	lln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	store := auth.NewStore()
	links := &gw.Links{Sessions: store, URL: "https://localhost/", Log: log,
		Member: func(int) (string, error) { return "alice", nil }}
	go func() { _ = links.Serve(ctx, lln) }()

	hub := realtime.New(func(ctx context.Context, topic string) (any, error) { return e.d.Snapshot(ctx, topic) }, nil)
	go hub.Run(ctx)
	link := &gw.Link{Path: sock, Log: log, Peer: func() (int, error) { return uid, nil },
		Handler: Linked(Options{Daemon: e.d, Hub: hub, Log: log})}
	go link.Run(ctx)

	srv := httptest.NewUnstartedServer(nil)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	ui, _ := Gateway(GatewayOptions{
		Sessions: store, Links: links, Port: port, Log: log,
		Host: func(h string) bool { return h == "127.0.0.1" },
		Login: func(_ context.Context, user, pw, _ string) (auth.Owner, error) {
			if user == "alice" && pw == "secret" {
				return auth.Owner{UID: uid, User: "alice"}, nil
			}
			return auth.Owner{}, &auth.Refusal{Status: http.StatusUnauthorized, Text: "no"}
		},
	})
	srv.Config.Handler = ui
	srv.Start()
	t.Cleanup(srv.Close)
	origin := "http://127.0.0.1:" + strconv.Itoa(port)

	do := func(method, path, body, cookie string) *http.Response {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Origin", "https://127.0.0.1:"+strconv.Itoa(port))
		if cookie != "" {
			req.Header.Set("Cookie", auth.CookieName+"="+cookie)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	res := do("POST", "/api/login", `{"user":"alice","password":"secret"}`, "")
	var tok string
	for _, c := range res.Cookies() {
		if c.Name == auth.CookieName {
			tok = c.Value
		}
	}
	if res.StatusCode != http.StatusNoContent || tok == "" {
		t.Fatalf("login: %d", res.StatusCode)
	}
	res = do("GET", "/api/v1/status", "", tok)
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "version") {
		t.Fatalf("status over the link: %d %s", res.StatusCode, body)
	}

	h := http.Header{}
	h.Set("Cookie", auth.CookieName+"="+tok)
	h.Set("Origin", "https://127.0.0.1:"+strconv.Itoa(port))
	wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
	defer wcancel()
	c, _, err := websocket.Dial(wctx, "ws"+strings.TrimPrefix(origin, "http")+"/ws", &websocket.DialOptions{HTTPHeader: h})
	if err != nil {
		t.Fatalf("WebSocket over the link: %v", err)
	}
	defer c.CloseNow()
	if err := c.Write(wctx, websocket.MessageText, []byte(`{"type":"sub","topic":"repos"}`)); err != nil {
		t.Fatal(err)
	}
	if _, msg, err := c.Read(wctx); err != nil || !strings.Contains(string(msg), "repos") {
		t.Fatalf("event: %s %v", msg, err)
	}
	if res := do("DELETE", "/api/session", "", tok); res.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", res.StatusCode)
	}
	for {
		if _, _, err := c.Read(wctx); err != nil {
			if wctx.Err() != nil {
				t.Fatal("the logout did not close the WebSocket")
			}
			break
		}
	}
}
