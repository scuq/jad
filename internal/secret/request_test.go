package secret

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/scuq/aditor/internal/guest"
	"github.com/scuq/aditor/internal/proto"
)

func serve(t *testing.T) (*Manager, string) {
	t.Helper()
	dir := t.TempDir()
	o := opts(dir)
	o.AskTimeout = 300 * time.Millisecond
	m := open(t, o)
	sock := filepath.Join(dir, "req.sock")
	ln, err := m.Serve("r1", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return m, sock
}

func get(sock, name string) (string, error) {
	rep, err := guest.SecretCall(sock, proto.SecretCall{Op: proto.OpSecretGet, Name: name})
	return string(rep.Value), err
}

func ask(sock, name string) (proto.SecretReply, error) {
	return guest.SecretCall(sock, proto.SecretCall{Op: proto.OpSecretRequest, Name: name})
}

// waitRequest returns the first waiting request.
func waitRequest(t *testing.T, m *Manager) Request {
	t.Helper()
	for range 100 {
		if r := m.Requests(); len(r) > 0 {
			return r[0]
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no request")
	return Request{}
}

func TestGetOnlyWithGrant(t *testing.T) {
	m, sock := serve(t)
	_ = m.Set("tok", []byte("value-1"))
	if _, err := get(sock, "tok"); err == nil || !strings.Contains(err.Error(), ErrNoGrant.Error()) {
		t.Fatalf("get with no grant: %v", err)
	}
	// A missing secret gives the same answer, so a container cannot probe
	// the names of the store.
	_, err1 := get(sock, "missing")
	if err1 == nil || err1.Error() != ErrNoGrant.Error() {
		t.Fatalf("get of a missing secret: %v", err1)
	}
	if _, err := m.Grant("user", "r2", "tok", "5m", "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := get(sock, "tok"); err == nil {
		t.Fatal("r1 read a grant of r2")
	}
	_, _ = m.Grant("user", "r1", "tok", "5m", "user")
	if v, err := get(sock, "tok"); err != nil || v != "value-1" {
		t.Fatalf("get in the grant = %q, %v", v, err)
	}
}

func TestRequestAllowDenyTimeout(t *testing.T) {
	m, sock := serve(t)
	_ = m.Set("tok", []byte("value-2"))

	// No answer: refused at the deadline.
	if _, err := ask(sock, "tok"); err == nil || !strings.Contains(err.Error(), "no answer") {
		t.Fatalf("request with no answer: %v", err)
	}

	// Allow.
	done := make(chan error, 1)
	go func() { _, err := ask(sock, "tok"); done <- err }()
	r := waitRequest(t, m)
	if r.Repo != "r1" || r.Name != "tok" || !r.Known || r.Count != 1 {
		t.Fatalf("request = %+v", r)
	}
	g, err := m.Answer(r.ID, true, "5m")
	if err != nil || g == nil || g.Source != "request" {
		t.Fatalf("Answer = %+v, %v", g, err)
	}
	if err := <-done; err != nil {
		t.Fatalf("allowed request: %v", err)
	}
	if v, err := get(sock, "tok"); err != nil || v != "value-2" {
		t.Fatalf("get after allow = %q, %v", v, err)
	}
	if _, err := m.Answer(r.ID, true, "5m"); !errors.Is(err, ErrNoRequest) {
		t.Fatalf("second answer: %v", err)
	}

	// Deny, then the same request is refused at once for a minute.
	_ = m.Set("other", []byte("x"))
	go func() { _, err := ask(sock, "other"); done <- err }()
	r = waitRequest(t, m)
	if _, err := m.Answer(r.ID, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("denied request: %v", err)
	}
	start := time.Now()
	if _, err := ask(sock, "other"); err == nil || time.Since(start) > 100*time.Millisecond {
		t.Fatalf("second request after deny: %v after %s", err, time.Since(start))
	}
	if _, err := ask(sock, "bad name"); err == nil {
		t.Fatal("request with a bad name")
	}
}
