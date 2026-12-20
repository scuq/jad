package loginhelper

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/scuq/jad/internal/auth"
	"github.com/scuq/jad/internal/gateway"
)

type pamFailure struct{ account bool }

func (f pamFailure) Error() string        { return "the account expired" }
func (f pamFailure) AccountRefused() bool { return f.account }

type fixture struct {
	path    string
	mu      sync.Mutex
	started []string
	peerErr error
}

func start(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{path: filepath.Join(t.TempDir(), "login.sock")}
	ln, err := net.Listen("unix", f.path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = Serve(ctx, ln, Options{
			Authenticate: func(user string, pw []byte) error {
				switch {
				case user == "fault":
					return errors.New("pam broke")
				case string(pw) != "secret":
					return pamFailure{}
				case user == "expired":
					return pamFailure{account: true}
				}
				return nil
			},
			Account: func(user string) (int, error) {
				if user == "outsider" {
					return 1002, errors.New("not in the group")
				}
				return 1000, nil
			},
			Start: func(user string, _ int) error {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.started = append(f.started, user)
				return nil
			},
			Peer: func(net.Conn) error {
				f.mu.Lock()
				defer f.mu.Unlock()
				return f.peerErr
			},
		})
	}()
	t.Cleanup(func() { cancel(); <-done })
	return f
}

func (f *fixture) login(t *testing.T, user, pw, addr string) (auth.Owner, *auth.Refusal, error) {
	t.Helper()
	o, err := gateway.Login(context.Background(), f.path, user, pw, addr)
	var rf *auth.Refusal
	if errors.As(err, &rf) {
		return o, rf, nil
	}
	return o, nil, err
}

func TestLogin(t *testing.T) {
	f := start(t)
	o, rf, err := f.login(t, "alice", "secret", "192.0.2.1")
	if err != nil || rf != nil || o.UID != 1000 || o.User != "alice" {
		t.Fatalf("owner %+v refusal %v err %v", o, rf, err)
	}
	if s := f.list(); len(s) != 1 || s[0] != "alice" {
		t.Errorf("started %v", s)
	}
}

func TestRefusals(t *testing.T) {
	f := start(t)
	for _, c := range []struct {
		user, pw string
		status   int
	}{
		{"alice", "wrong", http.StatusUnauthorized},
		{"nobody", "wrong", http.StatusUnauthorized},
		{"root", "secret", http.StatusUnauthorized},
		{"Bad Name", "secret", http.StatusUnauthorized},
		{"expired", "secret", http.StatusForbidden},
		{"outsider", "secret", http.StatusForbidden},
	} {
		_, rf, err := f.login(t, c.user, c.pw, "192.0.2."+c.user[:1])
		if err != nil || rf == nil || rf.Status != c.status {
			t.Errorf("%s: refusal %+v err %v, want status %d", c.user, rf, err, c.status)
		}
	}
	if rf := must(f.login(t, "alice", "wrong", "192.0.2.9")); rf.Text != rfText(f, t, "nobody") {
		t.Errorf("the text tells if the user exists: %q", rf.Text)
	}
	if s := f.list(); len(s) != 0 {
		t.Errorf("started %v", s)
	}
	if _, rf, err := f.login(t, "fault", "secret", "192.0.2.8"); err == nil || rf != nil {
		t.Errorf("a fault: refusal %v err %v", rf, err)
	}
}

func (f *fixture) list() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.started...)
}

func must(_ auth.Owner, rf *auth.Refusal, _ error) *auth.Refusal { return rf }

func rfText(f *fixture, t *testing.T, user string) string {
	return must(f.login(t, user, "wrong", "192.0.2.10")).Text
}

func TestLimitPerAddressAndUser(t *testing.T) {
	f := start(t)
	for i := range 6 {
		if rf := must(f.login(t, "alice", "wrong", "192.0.2.1")); rf.Status != http.StatusUnauthorized {
			t.Fatalf("try %d: %+v", i, rf)
		}
	}
	// Each further try from the address or for the user waits, also with
	// the correct password.
	for _, c := range [][2]string{{"alice", "192.0.2.2"}, {"bob", "192.0.2.1"}} {
		rf := must(f.login(t, c[0], "secret", c[1]))
		if rf == nil || rf.Status != http.StatusTooManyRequests || rf.RetryAfter < time.Second {
			t.Errorf("%v: %+v", c, rf)
		}
	}
	if _, rf, _ := f.login(t, "bob", "secret", "192.0.2.3"); rf != nil {
		t.Errorf("another user and address: %+v", rf)
	}
}

func TestOnlyTheGatewayCanAsk(t *testing.T) {
	f := start(t)
	f.mu.Lock()
	f.peerErr = errors.New("not the gateway")
	f.mu.Unlock()
	if _, _, err := f.login(t, "alice", "secret", "192.0.2.1"); err == nil {
		t.Fatal("a peer that is not the gateway got an answer")
	}
}
