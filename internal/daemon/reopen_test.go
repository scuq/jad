package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The agent sessions that run at a stop start again at the next start, each
// with the id of its conversation.
func TestReopenResumesAgentSessions(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	const id = "019b4f2e-7c1a-7d33-9a2e-1f2b3c4d5e6f"
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	rollout := filepath.Join(e.guestHome(r.ID), ".codex", "sessions", "2026", "12", "23")
	if err := os.MkdirAll(rollout, 0o700); err != nil {
		t.Fatal(err)
	}
	// A Codex that keeps its rollout file open, as Codex does.
	fake := filepath.Join(dir, "codex")
	script := "#!/bin/sh\nprintf 'args=%s\\n' \"$*\" >> " + out + "\nexec 7>>" + filepath.Join(rollout, "rollout-2026-12-23T10-00-00-"+id+".jsonl") + "\nexec cat >/dev/null\n"
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	old := sessionArgv
	t.Cleanup(func() { sessionArgv = old })
	sessionArgv = map[string][]string{"codex": {fake}, "shell": {"sh"}}

	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	e.runGuest(r.ID)
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })
	if _, err := e.d.StartSession(ctx, r.ID, "codex", 80, 24, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.StartSession(ctx, r.ID, "shell", 80, 24, ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the guest finds the Codex session id", func() bool {
		list, _ := e.d.Sessions(ctx, r.ID)
		for _, s := range list {
			if s.Kind == "codex" && s.Resume == id {
				return true
			}
		}
		return false
	})
	if err := e.d.Stop(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(e.d.reopenPath(r.ID))
	if err != nil || string(b) != `[{"kind":"codex","resume":"`+id+`"}]` {
		t.Fatalf("reopen.json = %s, %v", b, err)
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the start resumes the Codex session", func() bool {
		b, _ := os.ReadFile(out)
		return strings.Contains(string(b), "args=resume "+id)
	})
	if _, err := os.Stat(e.d.reopenPath(r.ID)); !os.IsNotExist(err) {
		t.Fatalf("reopen.json stays after the start: %v", err)
	}
}
