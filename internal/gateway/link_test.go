package gateway

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/scuq/jad/internal/auth"
)

func newLinks(t *testing.T, member func(int) (string, error)) (*Links, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "link.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	l := &Links{Sessions: auth.NewStore(), URL: "https://localhost:7433/", CA: "PEM",
		Log: slog.New(slog.DiscardHandler), Member: member}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = l.Serve(ctx, ln) }()
	return l, path
}

func runLink(t *testing.T, path string, h http.Handler, peer int) *Link {
	t.Helper()
	k := &Link{Path: path, Handler: h, Log: slog.New(slog.DiscardHandler),
		Peer: func() (int, error) { return peer, nil }}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go k.Run(ctx)
	return k
}

func TestLinkCarriesRequestsAndTickets(t *testing.T) {
	uid := os.Getuid()
	l, path := newLinks(t, func(u int) (string, error) { return "alice", nil })
	runLink(t, path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "daemon "+r.URL.Path)
	}), uid)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if !l.Wait(ctx, uid) {
		t.Fatal("no link")
	}
	req, _ := http.NewRequest("GET", "http://jad/api/v1/status", nil)
	res, err := l.RoundTripper(uid).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(b) != "daemon /api/v1/status" {
		t.Errorf("body %q", b)
	}
	if l.RoundTripper(uid+1) != nil {
		t.Error("a link of another user")
	}
}

func TestTicketOfTheLinkOwner(t *testing.T) {
	uid := os.Getuid()
	l, path := newLinks(t, func(int) (string, error) { return "alice", nil })
	k := runLink(t, path, http.NotFoundHandler(), uid)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	l.Wait(ctx, uid)
	var tk Ticket
	var err error
	for ctx.Err() == nil {
		if tk, err = k.Ticket(ctx); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil || tk.CA != "PEM" || tk.URL != "https://localhost:7433/#ticket="+tk.Ticket {
		t.Fatalf("ticket %+v err %v", tk, err)
	}
	tok, ok := l.Sessions.Redeem(tk.Ticket)
	if !ok {
		t.Fatal("redeem")
	}
	r, _ := http.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: tok})
	if s, ok := l.Sessions.Lookup(r); !ok || s.Owner != (auth.Owner{UID: uid, User: "alice"}) {
		t.Errorf("session %+v", s)
	}
}

func TestLinkRefusesOutsiders(t *testing.T) {
	uid := os.Getuid()
	l, path := newLinks(t, func(int) (string, error) { return "", errors.New("not in jad-users") })
	runLink(t, path, http.NotFoundHandler(), uid)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if l.Wait(ctx, uid) {
		t.Fatal("the gateway took a link of a user outside the group")
	}
}

func TestDaemonRefusesAnotherGateway(t *testing.T) {
	uid := os.Getuid()
	_, path := newLinks(t, func(int) (string, error) { return "alice", nil })
	k := &Link{Path: path, Handler: http.NotFoundHandler(), Log: slog.New(slog.DiscardHandler),
		Peer: func() (int, error) { return uid + 1, nil }}
	if err := k.serve(context.Background()); !errors.Is(err, errPeer) {
		t.Fatalf("err %v", err)
	}
}

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	write := func(s string) string {
		p := filepath.Join(dir, "gateway.json")
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	c, err := Load(write(`{}`))
	if err != nil || c.Listen != DefaultListen || c.Port() != 7433 {
		t.Fatalf("%+v %v", c, err)
	}
	for _, bad := range []string{`{"listen":"7433"}`, `{"cert":"/a.pem"}`, `{"listen":1}`, `{`} {
		if _, err := Load(write(bad)); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
	if _, err := Load(filepath.Join(dir, "none.json")); err == nil {
		t.Error("a missing file: no error")
	}
}
