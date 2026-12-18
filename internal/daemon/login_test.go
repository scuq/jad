package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// codexFile returns a Codex login file of a ChatGPT login.
func codexFile(account, refresh string, at time.Time) []byte {
	b, _ := json.Marshal(map[string]any{
		"OPENAI_API_KEY": nil,
		"tokens": map[string]string{
			"id_token": "a.b.c", "access_token": "acc-" + refresh, "refresh_token": refresh, "account_id": account,
		},
		"last_refresh": at.UTC().Format(time.RFC3339Nano),
	})
	return b
}

func TestDefaultLoginServesReposWithoutOwnLogin(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.d.SetDefaultLogin("shell", "claude-token", "x"); !errors.Is(err, ErrBadLogin) {
		t.Errorf("default login of a shell: %v", err)
	}
	if err := e.d.SetDefaultLogin("claude", "claude-token", "missing"); err == nil {
		t.Error("a default login with a missing secret")
	}
	if err := e.d.SetupLogin("claude", "claude-token", []byte("a\nb")); !errors.Is(err, ErrBadLogin) {
		t.Errorf("a token with two lines: %v", err)
	}
	if err := e.d.SetupLogin("claude", "openai-key", []byte("x")); !errors.Is(err, ErrBadLogin) {
		t.Errorf("a codex kind for claude: %v", err)
	}
	if err := e.d.SetupLogin("claude", "claude-token", []byte("  shared-token-77\n")); err != nil {
		t.Fatal(err)
	}
	if v, _ := e.d.Secrets().Value("login-claude"); string(v) != "shared-token-77" {
		t.Fatalf("stored value %q", v)
	}
	// The setting survives a restart of the daemon.
	if err := e.d.loadLogins(); err != nil || e.d.DefaultLogins()["claude"].Secret != "login-claude" {
		t.Fatalf("after reload: %+v %v", e.d.DefaultLogins(), err)
	}

	out := filepath.Join(t.TempDir(), "env")
	old := sessionArgv
	t.Cleanup(func() { sessionArgv = old })
	sessionArgv = map[string][]string{
		"claude": {"sh", "-c", `printf 'claude=%s\n' "$CLAUDE_CODE_OAUTH_TOKEN" >> ` + out},
		"codex":  {"true"},
		"shell":  {"true"},
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	e.runGuest(r.ID)
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })
	start := func() {
		t.Helper()
		if _, err := e.d.StartSession(ctx, r.ID, "claude", 80, 24, ""); err != nil {
			t.Fatal(err)
		}
	}
	start()
	waitFor(t, "default login", func() bool {
		b, _ := os.ReadFile(out)
		return bytes.Contains(b, []byte("claude=shared-token-77\n"))
	})
	if b, err := os.ReadFile(filepath.Join(e.guestHome(r.ID), ".claude.json")); err != nil || !bytes.Contains(b, []byte("hasCompletedOnboarding")) {
		t.Errorf("first-start state: %q %v", b, err)
	}

	// An own login of the repo wins over the default.
	if err := e.d.Secrets().Set("own", []byte("own-token-12")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.SetLogin(r.ID, "claude", "claude-token", "own"); err != nil {
		t.Fatal(err)
	}
	start()
	waitFor(t, "own login", func() bool {
		b, _ := os.ReadFile(out)
		return bytes.Contains(b, []byte("claude=own-token-12\n"))
	})
	audit, _ := os.ReadFile(e.p.Audit())
	if bytes.Contains(audit, []byte("shared-token-77")) || bytes.Contains(audit, []byte("own-token-12")) {
		t.Fatal("the audit log holds a value")
	}
	if err := e.d.SetDefaultLogin("claude", "", ""); err != nil || len(e.d.DefaultLogins()) != 0 {
		t.Fatalf("remove: %v %+v", err, e.d.DefaultLogins())
	}
}

func TestCodexLoginFileGoesInAndNewerComesBack(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, bad := range [][]byte{
		[]byte("not json"),
		[]byte(`{"OPENAI_API_KEY":"sk-x","tokens":null}`),
		codexFile("", "r0", t0),
	} {
		if err := e.d.SetupLogin("codex", "codex-chatgpt", bad); !errors.Is(err, ErrBadLogin) {
			t.Errorf("SetupLogin(%s) = %v", bad, err)
		}
	}
	// The import reads the login of the host user.
	host := t.TempDir()
	t.Setenv("CODEX_HOME", host)
	if err := os.WriteFile(filepath.Join(host, "auth.json"), codexFile("acct-1", "r0", t0), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.d.ImportCodexLogin(); err != nil {
		t.Fatal(err)
	}
	if l := e.d.DefaultLogins()["codex"]; l.Kind != "codex-chatgpt" || l.Secret != "login-codex" {
		t.Fatalf("default %+v", l)
	}

	old := sessionArgv
	t.Cleanup(func() { sessionArgv = old })
	sessionArgv = map[string][]string{"codex": {"true"}, "shell": {"true"}, "claude": {"true"}}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	e.runGuest(r.ID)
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })
	inBox := filepath.Join(e.guestHome(r.ID), ".codex", "auth.json")
	if _, err := e.d.StartSession(ctx, r.ID, "codex", 80, 24, ""); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(inBox); err != nil || !bytes.Contains(b, []byte(`"r0"`)) {
		t.Fatalf("file in the container: %s %v", b, err)
	}
	if st, _ := os.Stat(inBox); st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode())
	}
	stored := func() string {
		v, _ := e.d.Secrets().Value("login-codex")
		return string(v)
	}
	put := func(b []byte) {
		t.Helper()
		if err := os.WriteFile(inBox, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Codex refreshed the login in the container: the store takes it.
	put(codexFile("acct-1", "r1", t0.Add(time.Hour)))
	e.d.pullLogin(ctx, r.ID)
	if !strings.Contains(stored(), `"r1"`) {
		t.Fatalf("newer login not taken: %s", stored())
	}
	// A newer file of another account is refused and in the audit log.
	put(codexFile("acct-evil", "r9", t0.Add(2*time.Hour)))
	e.d.pullLogin(ctx, r.ID)
	if !strings.Contains(stored(), `"r1"`) {
		t.Fatalf("login of another account taken: %s", stored())
	}
	if audit, _ := os.ReadFile(e.p.Audit()); !bytes.Contains(audit, []byte("another account")) {
		t.Error("the refusal is not in the audit log")
	}
	// An older file is not taken, and the next start replaces it.
	put(codexFile("acct-1", "r0", t0))
	if _, err := e.d.StartSession(ctx, r.ID, "codex", 80, 24, ""); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(inBox); !bytes.Contains(b, []byte(`"r1"`)) || !strings.Contains(stored(), `"r1"`) {
		t.Fatalf("after start: box %s store %s", b, stored())
	}
	// A newer file in the container at a start is taken first, so the
	// start does not put back the old one.
	put(codexFile("acct-1", "r2", t0.Add(3*time.Hour)))
	if _, err := e.d.StartSession(ctx, r.ID, "codex", 80, 24, ""); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(inBox); !bytes.Contains(b, []byte(`"r2"`)) || !strings.Contains(stored(), `"r2"`) {
		t.Fatalf("newer at start: box %s store %s", b, stored())
	}
}
