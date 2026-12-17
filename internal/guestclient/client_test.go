package guestclient_test

import (
	"context"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/scuq/aditor/internal/guest"
	"github.com/scuq/aditor/internal/guestclient"
	"github.com/scuq/aditor/internal/proto"
)

type sink struct {
	mu     sync.Mutex
	out    map[uint32]string
	events []proto.Event
}

func (s *sink) Term(id uint32, data []byte) {
	s.mu.Lock()
	s.out[id] += string(data)
	s.mu.Unlock()
}

func (s *sink) Event(ev proto.Event) {
	s.mu.Lock()
	s.events = append(s.events, ev)
	s.mu.Unlock()
}

func (s *sink) text(id uint32) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out[id]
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

// accept returns a client for the next connection of the guest.
func accept(t *testing.T, l net.Listener) (*guestclient.Client, *sink) {
	t.Helper()
	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	s := &sink{out: map[uint32]string{}}
	c, err := guestclient.New(conn, s)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = c.Serve() }()
	return c, s
}

// A session keeps its state across two daemon connections, and the second
// connection gets the earlier output one time.
func TestSessionOutlivesConnection(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "ctl.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	g := guest.New(guest.Config{CtlSocket: sock})
	go func() { _ = g.Run() }()
	ctx := context.Background()

	c1, s1 := accept(t, l)
	if c1.Hello.Proto < 1 {
		t.Fatalf("hello = %+v", c1.Hello)
	}
	var info proto.SessionInfo
	err = c1.Call(ctx, proto.MSessionStart, proto.SessionStart{
		Name: "t", Kind: "shell", Argv: []string{"sh"}, Env: []string{"PS1=", "MARK=m1"},
	}, &info)
	if err != nil || !info.Running {
		t.Fatalf("start = %+v, %v", info, err)
	}
	_ = c1.Input(info.ID, []byte("X=42; echo one-$MARK\n"))
	waitFor(t, "first output", func() bool { return strings.Contains(s1.text(info.ID), "one-m1") })
	c1.Close()

	c2, s2 := accept(t, l)
	var list []proto.SessionInfo
	if err := c2.Call(ctx, proto.MSessionList, nil, &list); err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := c2.Call(ctx, proto.MSessionReplay, proto.SessionRef{ID: info.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(s2.text(info.ID), "one-m1\r\n"); got != 1 {
		t.Fatalf("replay has the old output %d times: %q", got, s2.text(info.ID))
	}
	_ = c2.Input(info.ID, []byte("echo two-$X; exit 3\n"))
	waitFor(t, "state after reconnect", func() bool { return strings.Contains(s2.text(info.ID), "two-42") })
	waitFor(t, "exit event", func() bool {
		s2.mu.Lock()
		defer s2.mu.Unlock()
		return len(s2.events) == 1 && s2.events[0].Topic == proto.TopicSessionExit
	})
	if err := c2.Call(ctx, proto.MSessionList, nil, &list); err != nil || list[0].Running || list[0].ExitCode != 3 {
		t.Fatalf("list after exit = %+v, %v", list, err)
	}
	if err := c2.Call(ctx, proto.MSessionRemove, proto.SessionRef{ID: info.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c2.Call(ctx, "no.such", nil, nil); err == nil {
		t.Fatal("an unknown method gave no error")
	}
}

func TestResizeAndSignal(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "ctl.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() { _ = guest.New(guest.Config{CtlSocket: sock}).Run() }()
	ctx := context.Background()
	c, s := accept(t, l)

	var info proto.SessionInfo
	if err := c.Call(ctx, proto.MSessionStart, proto.SessionStart{Argv: []string{"sh"}, Env: []string{"PS1="}}, &info); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(ctx, proto.MSessionResize, proto.SessionResize{ID: info.ID, Cols: 132, Rows: 43}, nil); err != nil {
		t.Fatal(err)
	}
	_ = c.Input(info.ID, []byte("stty size\n"))
	waitFor(t, "new size", func() bool { return strings.Contains(s.text(info.ID), "43 132") })
	if err := c.Call(ctx, proto.MSessionSignal, proto.SessionSignal{ID: info.ID, Signal: 9}, nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "exit after SIGKILL", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.events) == 1
	})
}
