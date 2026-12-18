package daemon

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"
)

// readUntil reads the output of sub until it holds want.
func readUntil(t *testing.T, sub *TermSub, got *bytes.Buffer, want string) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for !bytes.Contains(got.Bytes(), []byte(want)) {
		select {
		case data, ok := <-sub.C:
			if !ok {
				r, _ := sub.Reason()
				t.Fatalf("output ended (reason %d) before %q", r, want)
			}
			got.Write(data)
		case <-deadline:
			t.Fatalf("no %q in %q", want, got.String())
		}
	}
}

func TestTermOutputAndReplayAfterReconnect(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	e.runGuest(r.ID)
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })
	info, err := e.d.StartSession(ctx, r.ID, "shell", 80, 24, "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "output buffer", func() bool {
		_, sub, err := e.d.Attach(r.ID, info.ID)
		if sub != nil {
			sub.Close()
		}
		return err == nil
	})

	_, sub, err := e.d.Attach(r.ID, info.ID)
	if err != nil || sub == nil {
		t.Fatalf("Attach = %v, %v", sub, err)
	}
	if err := e.d.Input(r.ID, info.ID, []byte("echo mark-$((6*7))\n")); err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	readUntil(t, sub, &got, "mark-42")

	// A new connection of the guest: the daemon resets the buffer and
	// asks for the replay, and the subscriber must attach again.
	c, err := e.d.guest(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	select {
	case <-time.After(10 * time.Second):
		t.Fatal("the subscription did not end after the reconnect")
	case <-func() chan struct{} {
		done := make(chan struct{})
		go func() {
			for range sub.C {
			}
			close(done)
		}()
		return done
	}():
	}
	if reason, _ := sub.Reason(); reason != EndResync {
		t.Fatalf("reason %d, want EndResync", reason)
	}
	waitFor(t, "replay after the reconnect", func() bool {
		st, s, err := e.d.Attach(r.ID, info.ID)
		if s != nil {
			s.Close()
		}
		return err == nil && bytes.Contains(st.Snapshot, []byte("mark-42"))
	})

	// The output of the session continues after the replay.
	_, sub, err = e.d.Attach(r.ID, info.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	if err := e.d.Input(r.ID, info.ID, []byte("echo after-$((1+1))\n")); err != nil {
		t.Fatal(err)
	}
	got.Reset()
	readUntil(t, sub, &got, "after-2")

	if _, _, err := e.d.Attach(r.ID, 999); err != ErrNoSession {
		t.Fatalf("unknown session: %v", err)
	}
	if err := e.d.Stop(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.d.Attach(r.ID, info.ID); err != ErrNoSession {
		t.Fatalf("after stop: %v", err)
	}
}
