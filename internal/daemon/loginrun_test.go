package daemon

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/scuq/jad/internal/proto"
)

func TestLoginFromOutput(t *testing.T) {
	tok := "sk-ant-oat01-" + strings.Repeat("Ab9_-", 20)
	out := []byte("Visit https://example.invalid\r\n\x1b[1mold sk-ant-oat01-" + strings.Repeat("x", 30) +
		"\x1b[0m\r\nYour token:\r\n\x1b[32m" + tok + "\x1b[39m\r\nStore it safely.\r\n")
	if v, kind := loginFromOutput("claude", out); string(v) != tok || kind != "claude-token" {
		t.Errorf("claude: %q %q", v, kind)
	}
	if v, _ := loginFromOutput("claude", []byte("no token here")); v != nil {
		t.Errorf("claude without a token: %q", v)
	}
	file := codexFile("acct-1", "r0", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	enc := base64.StdEncoding.EncodeToString(file)
	out = []byte("Open the page and type ABCD-1234\r\n\n" + codexBegin + enc[:20] + "\r\n" + enc[20:] + codexEnd + "\n")
	if v, kind := loginFromOutput("codex", out); string(v) != string(file) || kind != "codex-chatgpt" {
		t.Errorf("codex: %q %q", v, kind)
	}
	for _, bad := range []string{codexBegin + "!!!" + codexEnd, codexBegin + enc, "nothing"} {
		if v, _ := loginFromOutput("codex", []byte(bad)); v != nil {
			t.Errorf("codex from %q: %q", bad, v)
		}
	}
}

func TestLoginRunStoresTheLoginForAllRepos(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	tok := "sk-ant-oat01-" + strings.Repeat("Z", 40)
	old := loginScripts
	t.Cleanup(func() { loginScripts = old })
	loginScripts = map[string]string{
		"claude": `printf 'Token:\n\033[1m%s\033[0m\n' ` + tok,
		"codex":  `echo no login; exit 3`,
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	e.runGuest(r.ID)
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })
	if _, err := e.d.StartLoginRun(ctx, r.ID, "shell"); err == nil {
		t.Error("a login run of a shell")
	}

	info, err := e.d.StartLoginRun(ctx, r.ID, "claude")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "claude run ends", func() bool { return e.d.LoginRuns()["claude"].State == "done" })
	if v, _ := e.d.Secrets().Value("login-claude"); string(v) != tok {
		t.Fatalf("stored %q", v)
	}
	if l := e.d.DefaultLogins()["claude"]; l.Kind != "claude-token" || l.Secret != "login-claude" {
		t.Fatalf("default %+v", l)
	}
	// The session and its output are gone after a run that worked.
	if e.d.term(r.ID, info.ID, false) != nil {
		t.Error("the buffer of the run is still there")
	}
	list, _ := e.d.Sessions(ctx, r.ID)
	for _, s := range list {
		if s.ID == info.ID {
			t.Error("the session of the run is still in the guest")
		}
	}

	info, err = e.d.StartLoginRun(ctx, r.ID, "codex")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "codex run ends", func() bool { return e.d.LoginRuns()["codex"].State == "failed" })
	if run := e.d.LoginRuns()["codex"]; !strings.Contains(run.Error, "exit code 3") {
		t.Errorf("run %+v", run)
	}
	if e.d.term(r.ID, info.ID, false) == nil {
		t.Error("a failed run lost its output")
	}
	if _, ok := e.d.DefaultLogins()["codex"]; ok {
		t.Error("a failed run set a login")
	}
	audit, _ := os.ReadFile(e.p.Audit())
	if strings.Contains(string(audit), tok) {
		t.Fatal("the audit log holds the token")
	}
}

func TestLoginPrompt(t *testing.T) {
	out := []byte("\x1b]8;;https://claude.ai/oauth/authorize?code=true&state=s1\x07https://claude.ai/oauth/authorize?code=true&state=s1\x1b]8;;\x07\r\n" +
		"https://evil.example/oauth/authorize?x\r\nhttps://user@claude.ai/x https://claude.ai:8443/x\r\n")
	if link, code := loginPrompt("claude", out); link != "https://claude.ai/oauth/authorize?code=true&state=s1" || code != "" {
		t.Errorf("claude: %q %q", link, code)
	}
	out = []byte("Open https://auth.openai.com/codex/device.\r\nEnter this code: \x1b[1mWXYZ-98765\x1b[0m\r\n")
	if link, code := loginPrompt("codex", out); link != "https://auth.openai.com/codex/device" || code != "WXYZ-98765" {
		t.Errorf("codex: %q %q", link, code)
	}
	if link, _ := loginPrompt("codex", []byte("https://claude.ai/oauth/authorize?x")); link != "" {
		t.Errorf("a link of the other agent: %q", link)
	}
}

func TestLoginRunTakesCodeAndCancel(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	old := loginScripts
	t.Cleanup(func() { loginScripts = old })
	loginScripts = map[string]string{
		"claude": `printf 'Open https://claude.ai/oauth/authorize?s=1\nPaste code: '; read c; printf '\nsk-ant-oat01-%s\n' "$c"`,
		"codex":  `printf 'Open https://auth.openai.com/codex/device\nCode: ABCD-12345\n'; sleep 60`,
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	e.runGuest(r.ID)
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })
	if err := e.d.SendLoginCode("claude", []byte("x")); err == nil {
		t.Error("a code with no run")
	}

	if _, err := e.d.StartLoginRun(ctx, r.ID, "claude"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "sign-in link", func() bool { return e.d.LoginRuns()["claude"].URL == "https://claude.ai/oauth/authorize?s=1" })
	if err := e.d.SendLoginCode("claude", []byte("a\nb")); err == nil {
		t.Error("a code with two lines")
	}
	if err := e.d.SendLoginCode("claude", []byte(" "+strings.Repeat("K", 30)+" \n")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "claude run ends", func() bool { return e.d.LoginRuns()["claude"].State == "done" })
	if v, _ := e.d.Secrets().Value("login-claude"); string(v) != "sk-ant-oat01-"+strings.Repeat("K", 30) {
		t.Fatalf("stored %q", v)
	}

	info, err := e.d.StartLoginRun(ctx, r.ID, "codex")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "device code", func() bool {
		run := e.d.LoginRuns()["codex"]
		return run.URL == "https://auth.openai.com/codex/device" && run.Code == "ABCD-12345"
	})
	if err := e.d.CancelLoginRun(ctx, "codex"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "cancel", func() bool { return e.d.LoginRuns()["codex"].Error == "you cancelled the login" })
	if e.d.term(r.ID, info.ID, false) != nil {
		t.Error("a cancelled run kept its output")
	}
	if err := e.d.CancelLoginRun(ctx, "codex"); err == nil {
		t.Error("cancel with no run")
	}
}

func TestStrayLoginRunEndsAfterRestart(t *testing.T) {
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
	c, err := e.d.guest(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	// A run that a daemon before this one started: the guest has it, the
	// daemon does not track it.
	var info proto.SessionInfo
	if err := c.Call(ctx, proto.MSessionStart, proto.SessionStart{
		Name: "claude login", Kind: "login-claude", Argv: []string{"sleep", "60"}, Cols: 80, Rows: 24,
	}, &info); err != nil {
		t.Fatal(err)
	}
	e.d.resync(r.ID, c)
	waitFor(t, "stray run removed", func() bool {
		list, _ := e.d.Sessions(ctx, r.ID)
		for _, s := range list {
			if s.ID == info.ID {
				return false
			}
		}
		return true
	})
}

func TestCloseSession(t *testing.T) {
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
	c, err := e.d.guest(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	start := func(argv ...string) proto.SessionInfo {
		var info proto.SessionInfo
		if err := c.Call(ctx, proto.MSessionStart, proto.SessionStart{
			Name: "shell", Kind: "shell", Argv: argv, Cols: 80, Rows: 24,
		}, &info); err != nil {
			t.Fatal(err)
		}
		return info
	}
	state := func(id uint32) (found, running bool) {
		list, _ := e.d.Sessions(ctx, r.ID)
		for _, s := range list {
			if s.ID == id {
				return true, s.Running
			}
		}
		return false, false
	}

	exited := start("true")
	waitFor(t, "session exits", func() bool { f, run := state(exited.ID); return f && !run })
	if err := e.d.CloseSession(ctx, r.ID, exited.ID); err != nil {
		t.Fatal(err)
	}
	if f, _ := state(exited.ID); f {
		t.Error("an exited session stays after close")
	}

	running := start("sleep", "60")
	if err := e.d.CloseSession(ctx, r.ID, running.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running session removed", func() bool { f, _ := state(running.ID); return !f })

	// A process that ignores SIGHUP gets SIGKILL.
	old := closeKill
	closeKill = 100 * time.Millisecond
	t.Cleanup(func() { closeKill = old })
	stubborn := start("sh", "-c", "trap '' HUP; sleep 60")
	if err := e.d.CloseSession(ctx, r.ID, stubborn.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "stubborn session removed", func() bool { f, _ := state(stubborn.ID); return !f })

	if err := e.d.CloseSession(ctx, r.ID, 9999); !errors.Is(err, ErrNoSession) {
		t.Errorf("close of no session: %v", err)
	}
}
