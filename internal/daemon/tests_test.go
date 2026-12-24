package daemon

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/scuq/jad/internal/paths"
	"github.com/scuq/jad/internal/podman"
	"github.com/scuq/jad/internal/registry"
)

// A test container of a repo: only that repo reaches it, port 22 of its
// name leads to sshd, a port that is not linked is refused, and the end
// removes it and empties the ssh files of the repo.
func TestTestContainer(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(e.p.Home, "other")
	_ = os.MkdirAll(other, 0o755)
	o, _, err := e.d.AddRepo(other)
	if err != nil {
		t.Fatal(err)
	}
	// sshd and a linked port: TCP servers of the test process. The guest of
	// the test container dials them on 127.0.0.1.
	sshd, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer sshd.Close()
	go func() {
		for {
			c, err := sshd.Accept()
			if err != nil {
				return
			}
			_, _ = c.Write([]byte("SSH-2.0-fake\r\n"))
			_ = c.Close()
		}
	}()
	oldPort, oldArgv := TestSSHPort, sshdArgv
	t.Cleanup(func() { TestSSHPort, sshdArgv = oldPort, oldArgv })
	TestSSHPort = sshd.Addr().(*net.TCPAddr).Port
	sshdArgv = func(string) []string { return []string{"sleep", "60"} }
	e.rt.HomeDir = "/home/jad"

	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	e.runGuest(r.ID)
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })

	if _, err := e.d.StartTest(ctx, r.ID, TestOptions{Life: "2h"}); !errors.Is(err, ErrBadTest) {
		t.Fatalf("a bad lifetime: %v", err)
	}
	if _, err := e.d.StartTest(ctx, r.ID, TestOptions{Life: "1h", Ports: []int{22}}); !errors.Is(err, ErrBadTest) {
		t.Fatalf("port 22 as a linked port: %v", err)
	}
	// The guest of the test container must be able to connect when the
	// container starts: start it in a goroutine that waits for the socket.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 200 {
			for _, x := range e.d.reg.List() {
				if x.TestOf == r.ID {
					if _, err := os.Stat(filepath.Join(e.p.Instance(x.ID), "ctl.sock")); err == nil {
						e.runGuest(x.ID)
						return
					}
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	tc, err := e.d.StartTest(ctx, r.ID, TestOptions{Life: "1h", Ports: []int{8080}})
	if err != nil {
		t.Fatal(err)
	}
	<-done
	if tc.Name != "proj-test" || tc.TestOf != r.ID || time.Until(tc.Until) < 59*time.Minute {
		t.Fatalf("StartTest = %+v", tc)
	}
	conf := filepath.Join(e.guestHome(r.ID), ".ssh", "jad", "proj-test.conf")
	defer func() {
		if t.Failed() {
			b, _ := os.ReadFile(e.p.Audit())
			t.Log(string(b))
		}
	}()
	waitFor(t, "the repo gets the ssh configuration", func() bool {
		b, _ := os.ReadFile(conf)
		return strings.Contains(string(b), "Host proj-test")
	})
	if b, _ := os.ReadFile(filepath.Join(e.guestHome(tc.ID), ".ssh", "jad", "authorized_keys")); !strings.HasPrefix(string(b), "ssh-ed25519 ") {
		t.Fatalf("authorized_keys of the test container: %q", b)
	}

	c, ok, err := e.d.routeTest(ctx, r.ID, "proj-test", 22)
	if !ok || err != nil {
		t.Fatalf("route port 22: %v %v", ok, err)
	}
	line, _ := bufio.NewReader(c).ReadString('\n')
	_ = c.Close()
	if !strings.HasPrefix(line, "SSH-2.0-fake") {
		t.Fatalf("through the route: %q", line)
	}
	if _, ok, err := e.d.routeTest(ctx, r.ID, "proj-test", 5432); !ok || err == nil || !strings.Contains(err.Error(), "not linked") {
		t.Fatalf("a port that is not linked: %v %v", ok, err)
	}
	if _, ok, _ := e.d.routeTest(ctx, o.ID, "proj-test", 22); ok {
		t.Fatal("another repo reaches the test container")
	}
	if _, ok, _ := e.d.routeTest(ctx, r.ID, "example.com", 443); ok {
		t.Fatal("a host of the network takes the route")
	}

	if tc2, err := e.d.ExtendTest(tc.ID, "4h"); err != nil || time.Until(tc2.Until) < 3*time.Hour {
		t.Fatalf("ExtendTest = %+v, %v", tc2, err)
	}
	if err := e.d.EndTest(ctx, tc.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.d.reg.Get(tc.ID); ok {
		t.Fatal("the test container is still registered")
	}
	if b, _ := os.ReadFile(conf); len(b) != 0 {
		t.Fatalf("the ssh configuration stays after the end: %q", b)
	}
	if _, ok, _ := e.d.routeTest(ctx, r.ID, "proj-test", 22); ok {
		t.Fatal("the route stays after the end")
	}
}

// TestPodmanMode: only a test container with the podman mode gets the
// capabilities of nested podman (ADR-026).
func TestPodmanMode(t *testing.T) {
	d := &Daemon{opt: Options{Paths: paths.Paths{State: t.TempDir(), Runtime: t.TempDir()}}}
	for _, c := range []struct {
		r    registry.Repo
		want bool
	}{
		{registry.Repo{ID: "a", Path: "/home/u/a", Name: "a"}, false},
		{registry.Repo{ID: "b", Path: "/home/u/b", Name: "b", TestPodman: true}, false},
		{registry.Repo{ID: "c", Path: "/home/u/c", Name: "c-test", TestOf: "a"}, false},
		{registry.Repo{ID: "d", Path: "/home/u/d", Name: "c-test2", TestOf: "a", TestPodman: true}, true},
	} {
		s, err := d.spec(c.r, "jad-"+c.r.ID, "img", "/home/jad")
		if err != nil {
			t.Fatal(err)
		}
		if s.Nested != c.want || (s.Labels[podman.LabelPodman] == "on") != c.want {
			t.Errorf("%s: nested %v, label %q, want %v", c.r.Name, s.Nested, s.Labels[podman.LabelPodman], c.want)
		}
	}
}
