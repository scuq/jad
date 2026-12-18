package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/scuq/aditor/internal/folder"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/scuq/aditor/internal/guest"
	"github.com/scuq/aditor/internal/paths"
	"github.com/scuq/aditor/internal/podman"
	"github.com/scuq/aditor/internal/proto"
	"github.com/scuq/aditor/internal/registry"
)

type env struct {
	d    *Daemon
	rt   *podman.Fake
	p    paths.Paths
	repo string // a directory below the home directory
	mt   *folder.Fake
}

func newEnv(t *testing.T, pid int) *env {
	t.Helper()
	base := t.TempDir()
	p := paths.Paths{
		State: filepath.Join(base, "state"), Runtime: filepath.Join(base, "run"),
		Config: filepath.Join(base, "cfg"), Home: filepath.Join(base, "home"),
	}
	repo := filepath.Join(p.Home, "proj")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(repo, ".git", "config"), nil, 0o644)
	rt := podman.NewFake()
	rt.Pid = pid
	mt := folder.NewFake()
	d, err := New(Options{Paths: p, Runtime: rt, SessionDir: repo, Mounter: mt})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return &env{d: d, rt: rt, p: p, repo: repo, mt: mt}
}

// runGuest starts a guest in the test process. Its peer process ID is the
// one of the test.
func (e *env) runGuest(id string) {
	g := guest.New(guest.Config{CtlSocket: filepath.Join(e.p.Instance(id), "ctl.sock"), Home: e.guestHome(id)})
	go func() { _ = g.Run() }()
}

// guestHome is the home directory of the guest of the repo.
func (e *env) guestHome(id string) string {
	return filepath.Join(filepath.Dir(e.p.Home), "guesthome-"+id)
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (e *env) connected(t *testing.T, id string) bool {
	st, err := e.d.StatusOf(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return st.Guest.Connected
}

func TestStartConnectsGuestAndStops(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	argv := strings.Join(e.rt.Created[0], " ")
	for _, want := range []string{
		"--network=none", "--cap-drop=ALL",
		"dst=/run/aditor,ro", "dst=/usr/local/bin/aditor-guest,ro",
		"dst=/work/.git/hooks,ro", "dst=/work/.git/config,ro",
		"type=volume,src=aditor-home-" + r.ID + ",dst=/home/aditor",
	} {
		if !strings.Contains(argv, want) {
			t.Errorf("argv has no %q:\n%s", want, argv)
		}
	}

	e.runGuest(r.ID)
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })
	info, err := e.d.StartSession(ctx, r.ID, "shell", 80, 24)
	if err != nil || !info.Running {
		t.Fatalf("StartSession = %+v, %v", info, err)
	}
	if _, err := e.d.StartSession(ctx, r.ID, "rm -rf", 80, 24); err != ErrBadKind {
		t.Fatalf("a bad kind: %v", err)
	}
	list, err := e.d.Sessions(ctx, r.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("Sessions = %+v, %v", list, err)
	}

	if err := e.d.Stop(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if len(e.rt.Containers) != 0 {
		t.Fatal("Stop left the container")
	}
	if _, err := os.Stat(e.p.Instance(r.ID)); !os.IsNotExist(err) {
		t.Fatalf("Stop left the socket directory: %v", err)
	}
	if st, _ := e.d.StatusOf(ctx, r.ID); st.State != "stopped" || st.Guest.Connected {
		t.Fatalf("status after Stop = %+v", st)
	}
}

func TestGuestOfOtherProcessIsRefused(t *testing.T) {
	e := newEnv(t, 1) // the container process is not the test process
	ctx := context.Background()
	r, _, _ := e.d.AddRepo(e.repo)
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	e.runGuest(r.ID)
	waitFor(t, "audit entry", func() bool {
		b, _ := os.ReadFile(e.p.Audit())
		return bytes.Contains(b, []byte(`"guest.refused"`))
	})
	if e.connected(t, r.ID) {
		t.Fatal("a process that is not process 1 of the container connected")
	}
}

func TestReconcileAttachesRunningContainer(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, _ := e.d.AddRepo(e.repo)
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	e.d.Close()

	// A new daemon with the same state and the same running container.
	d2, err := New(Options{Paths: e.p, Runtime: e.rt, Mounter: e.mt})
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	if err := d2.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	e.d = d2
	e.runGuest(r.ID)
	waitFor(t, "guest connects to the new daemon", func() bool { return e.connected(t, r.ID) })
}

func TestStartWithoutImage(t *testing.T) {
	e := newEnv(t, os.Getpid())
	e.rt.NoImage = true
	r, _, _ := e.d.AddRepo(e.repo)
	err := e.d.Start(context.Background(), r.ID)
	if err == nil || !strings.Contains(err.Error(), "aditor image build") {
		t.Fatalf("Start = %v", err)
	}
	if _, err := os.Stat(e.p.Instance(r.ID)); !os.IsNotExist(err) {
		t.Fatal("a failed start left the socket directory")
	}
}

func TestAPI(t *testing.T) {
	e := newEnv(t, os.Getpid())
	srv := httptest.NewServer(e.d.Handler())
	defer srv.Close()
	call := func(method, path string, body any) (int, map[string]any) {
		var b bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&b).Encode(body)
		}
		req, _ := http.NewRequest(method, srv.URL+path, &b)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	code, repo := call("POST", "/v1/repos", map[string]string{"path": e.repo})
	if code != http.StatusCreated {
		t.Fatalf("add = %d %v", code, repo)
	}
	id := repo["id"].(string)
	if code, _ := call("POST", "/v1/repos", map[string]string{"path": e.p.Home}); code != http.StatusBadRequest {
		t.Fatalf("add of the home directory = %d", code)
	}
	if code, st := call("POST", "/v1/repos/"+id+"/start", nil); code != http.StatusOK || st["state"] != "running" {
		t.Fatalf("start = %d %v", code, st)
	}
	if code, _ := call("DELETE", "/v1/repos/"+id, nil); code != http.StatusConflict {
		t.Fatalf("remove of a running repo = %d", code)
	}
	if code, _ := call("GET", "/v1/repos/"+id+"/sessions", nil); code != http.StatusConflict {
		t.Fatalf("sessions without a guest = %d", code)
	}
	if code, _ := call("POST", "/v1/repos/"+id+"/stop", nil); code != http.StatusOK {
		t.Fatalf("stop = %d", code)
	}
	if code, _ := call("DELETE", "/v1/repos/"+id+"?volumes=true", nil); code != http.StatusNoContent {
		t.Fatalf("remove = %d", code)
	}
	if len(e.rt.Volumes) != 1 || e.rt.Volumes[0] != HomeVolume(id) {
		t.Fatalf("removed volumes = %v", e.rt.Volumes)
	}
	if code, _ := call("POST", "/v1/repos/"+id+"/start", nil); code != http.StatusNotFound {
		t.Fatalf("start of a removed repo = %d", code)
	}
}

func TestGitModes(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
	r := registry.Repo{Path: dir}
	for mode, want := range map[registry.GitMode]int{
		registry.GitReadWrite: 0, registry.GitReadOnly: 1, registry.GitGuarded: 1,
	} {
		r.GitMode = mode
		m, err := gitMounts(r)
		if err != nil || len(m) != want {
			t.Errorf("%s: %d mounts, %v; want %d", mode, len(m), err, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".git", "hooks")); err != nil {
		t.Error("guarded mode made no hooks directory")
	}
}

func TestListenControlRefusesSecondDaemon(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "daemon.sock")
	ln, err := ListenControl(sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	if _, err := ListenControl(sock); err == nil {
		t.Fatal("a second listener opened")
	}
	st, _ := os.Stat(sock)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode = %v", st.Mode().Perm())
	}
}

func TestLoginGoesIntoTheAgentSessionOnly(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.SetLogin(r.ID, "claude", "claude-token", "missing"); err == nil {
		t.Fatal("SetLogin accepted a secret that is not in the store")
	}
	if err := e.d.Secrets().Set("tok", []byte("login-value-55")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.SetLogin(r.ID, "claude", "openai-key", "tok"); err == nil {
		t.Fatal("SetLogin accepted a codex kind for claude")
	}
	if _, err := e.d.SetLogin(r.ID, "claude", "claude-token", "tok"); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.d.reg.Get(r.ID); got.Logins["claude"].Secret != "tok" {
		t.Fatalf("Logins = %+v", got.Logins)
	}

	out := filepath.Join(t.TempDir(), "env")
	old := sessionArgv
	t.Cleanup(func() { sessionArgv = old })
	sessionArgv = map[string][]string{
		"claude": {"sh", "-c", `printf 'claude=%s\n' "$CLAUDE_CODE_OAUTH_TOKEN" >> ` + out},
		"shell":  {"sh", "-c", `printf 'shell=%s\n' "$CLAUDE_CODE_OAUTH_TOKEN" >> ` + out},
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	e.runGuest(r.ID)
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })
	for _, kind := range []string{"claude", "shell"} {
		if _, err := e.d.StartSession(ctx, r.ID, kind, 80, 24); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "both sessions write", func() bool {
		b, _ := os.ReadFile(out)
		return bytes.Count(b, []byte("\n")) == 2
	})
	b, _ := os.ReadFile(out)
	if !bytes.Contains(b, []byte("claude=login-value-55\n")) || !bytes.Contains(b, []byte("shell=\n")) {
		t.Fatalf("environment of the sessions:\n%s", b)
	}
	audit, _ := os.ReadFile(e.p.Audit())
	if bytes.Contains(audit, []byte("login-value-55")) {
		t.Fatal("the audit log holds the value")
	}

	// A login whose secret is gone stops the start and names the secret.
	if err := e.d.Secrets().Remove("tok"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.StartSession(ctx, r.ID, "claude", 80, 24); !errors.Is(err, ErrNoLogin) || !strings.Contains(err.Error(), `"tok"`) {
		t.Fatalf("start with a missing secret: %v", err)
	}
	if _, err := e.d.SetLogin(r.ID, "claude", "", ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.d.reg.Get(r.ID); got.Logins != nil {
		t.Fatalf("Logins after remove = %+v", got.Logins)
	}
}

func TestFilesThroughTheGuest(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	g := guest.New(guest.Config{CtlSocket: filepath.Join(e.p.Instance(r.ID), "ctl.sock"), WorkDir: e.repo})
	go func() { _ = g.Run() }()
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })

	w, err := e.d.WriteFile(ctx, r.ID, "a.txt", "one\n", "")
	if err != nil || w.Conflict {
		t.Fatalf("WriteFile = %+v, %v", w, err)
	}
	f, err := e.d.ReadFile(ctx, r.ID, "a.txt")
	if err != nil || f.Content != "one\n" || f.Hash != w.Hash {
		t.Fatalf("ReadFile = %+v, %v", f, err)
	}
	if _, err := e.d.ReadFile(ctx, r.ID, "../x"); !errors.Is(err, ErrFile) {
		t.Fatalf("a path out of the repo: %v", err)
	}
	l, err := e.d.ListFiles(ctx, r.ID, "")
	if err != nil || len(l.Entries) == 0 {
		t.Fatalf("ListFiles = %+v, %v", l, err)
	}

	// A change by another process reaches the topic files/ID.
	_ = os.WriteFile(filepath.Join(e.repo, "a.txt"), []byte("two\n"), 0o644)
	waitFor(t, "the change reaches the daemon", func() bool {
		return e.d.fileChanges(r.ID).Paths["a.txt"] > 0
	})
	if w, err := e.d.WriteFile(ctx, r.ID, "a.txt", "three\n", f.Hash); err != nil || !w.Conflict {
		t.Fatalf("stale write = %+v, %v", w, err)
	}

	srv := httptest.NewServer(e.d.Handler())
	defer srv.Close()
	req, _ := http.NewRequest("PUT", srv.URL+"/v1/repos/"+r.ID+"/file?path=a.txt", strings.NewReader(`{"content":"x","base_hash":"`+f.Hash+`"}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("PUT with a stale hash: %d", resp.StatusCode)
	}
	resp, _ = http.Get(srv.URL + "/v1/repos/" + r.ID + "/file?path=/etc/passwd")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET of an absolute path: %d", resp.StatusCode)
	}
}

func TestHostSkills(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	// ~/.claude/skills is a link on the host; ~/.agents/skills is missing.
	real := filepath.Join(e.p.Home, "my-skills")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(e.p.Home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(e.p.Home, ".claude", "skills")); err != nil {
		t.Fatal(err)
	}
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	argv := strings.Join(e.rt.Created[0], " ")
	if !strings.Contains(argv, "src="+real+",dst=/skills/claude,ro") {
		t.Errorf("no read-only skills mount in %s", argv)
	}
	if strings.Contains(argv, "/skills/agents") {
		t.Errorf("a mount of a missing host directory in %s", argv)
	}
	st, _ := e.d.StatusOf(ctx, r.ID)
	if st.RunSkills != "on" || st.NoSkills {
		t.Errorf("status %+v", st)
	}
	if err := e.d.Stop(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.SetSkills(r.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	argv = strings.Join(e.rt.Created[len(e.rt.Created)-1], " ")
	if strings.Contains(argv, "/skills/") {
		t.Errorf("skills mounted while off: %s", argv)
	}
	st, _ = e.d.StatusOf(ctx, r.ID)
	if st.RunSkills != "off" || !st.NoSkills {
		t.Errorf("status after off %+v", st)
	}
}

func TestSetGitModeAppliesAtStart(t *testing.T) {
	e := newEnv(t, os.Getpid())
	d := e.d
	r, _, err := d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.SetGitMode(r.ID, "open"); !errors.Is(err, registry.ErrBadGitMode) {
		t.Fatalf("bad mode: %v", err)
	}
	if _, err := d.SetGitMode(r.ID, registry.GitReadOnly); err != nil {
		t.Fatal(err)
	}
	if err := d.Start(context.Background(), r.ID); err != nil {
		t.Fatal(err)
	}
	st, err := d.StatusOf(context.Background(), r.ID)
	if err != nil || st.GitMode != registry.GitReadOnly || st.RunGitMode != registry.GitReadOnly {
		t.Fatalf("status = %+v, %v", st, err)
	}
	if _, err := d.SetGitMode(r.ID, registry.GitReadWrite); err != nil {
		t.Fatal(err)
	}
	st, _ = d.StatusOf(context.Background(), r.ID)
	if st.GitMode != registry.GitReadWrite || st.RunGitMode != registry.GitReadOnly {
		t.Fatalf("after the change: %+v", st)
	}
}

func TestFolderGrants(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(e.p.Home, "data")
	_ = os.MkdirAll(data, 0o700)
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	dir := e.p.Folders(r.ID)
	if !e.mt.M[dir].Shared {
		t.Fatal("Start did not share the folder directory")
	}
	if argv := strings.Join(e.rt.Created[0], " "); !strings.Contains(argv, "src="+dir+",dst=/folders,ro,bind-propagation=rslave") {
		t.Fatalf("no folder mount in %s", argv)
	}
	// The overlay of the image is below Config, so no grant can change the
	// image that the next build makes (ADR-007).
	_ = os.MkdirAll(e.p.ImageOverlay(), 0o700)
	_ = os.MkdirAll(filepath.Join(e.p.Home, ".claude"), 0o700)
	for _, bad := range []string{e.repo, filepath.Join(e.repo, ".git"), e.p.Home, e.p.State, e.p.ImageOverlay(), filepath.Join(e.p.Home, ".claude")} {
		if _, err := e.d.GrantFolder(ctx, r.ID, bad, false, "1h"); !errors.Is(err, folder.ErrRefused) {
			t.Errorf("grant of %s: %v", bad, err)
		}
	}
	g, err := e.d.GrantFolder(ctx, r.ID, data, false, "stop")
	if err != nil {
		t.Fatal(err)
	}
	mp := filepath.Join(dir, "data")
	if !e.mt.M[mp].ReadOnly || e.mt.Src[mp] != data {
		t.Fatalf("mounts after the grant: %+v %+v", e.mt.M, e.mt.Src)
	}
	if _, err := e.d.Folders().Extend(r.ID, g.ID, "5m"); err != nil {
		t.Fatal(err)
	}
	if err := e.d.Stop(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	// The grant got an end time, so it outlives the stop.
	if _, ok := e.mt.M[mp]; !ok || len(e.d.Folders().Grants(r.ID)) != 1 {
		t.Fatal("the extended grant ended at the stop")
	}
	if err := e.d.Folders().Revoke(r.ID, g.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.mt.M[mp]; ok {
		t.Fatal("revoke did not unmount")
	}
	// A failed read-only mount ends the grant.
	e.mt.IgnoreReadOnly = true
	if _, err := e.d.GrantFolder(ctx, r.ID, data, false, "1h"); !errors.Is(err, folder.ErrNotReadOnly) {
		t.Fatalf("grant with a writable mount: %v", err)
	}
	if len(e.d.Folders().Grants(r.ID)) != 0 {
		t.Fatal("the failed grant stays")
	}
}

func TestLanguageServerRelay(t *testing.T) {
	bin := t.TempDir()
	// A server that sends each message back.
	if err := os.WriteFile(filepath.Join(bin, "gopls"), []byte("#!/bin/sh\nexec cat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.StartLSP(ctx, r.ID, "go"); !errors.Is(err, ErrNoGuest) {
		t.Fatalf("without a guest: %v", err)
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	g := guest.New(guest.Config{CtlSocket: filepath.Join(e.p.Instance(r.ID), "ctl.sock"), WorkDir: e.repo})
	go func() { _ = g.Run() }()
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })

	if _, err := e.d.StartLSP(ctx, r.ID, "cobol"); !errors.Is(err, ErrLSP) {
		t.Fatalf("unknown language: %v", err)
	}
	l, err := e.d.StartLSP(ctx, r.ID, "go")
	if err != nil {
		t.Fatal(err)
	}
	msg := `{"jsonrpc":"2.0","id":1,"method":"initialize"}`
	if err := l.Send(ctx, []byte(msg)); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-l.Recv():
		if string(got) != msg {
			t.Fatalf("echo = %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no message from the server")
	}
	if err := l.Send(ctx, []byte("not json")); !errors.Is(err, ErrLSP) {
		t.Fatalf("a message that is not JSON: %v", err)
	}
	l.Close()
	if _, ok := <-l.Recv(); ok {
		t.Fatal("the channel stays open after Close")
	}
}

// A chat session gets the Claude login and takes only chat commands
// (ADR-010).
func TestChatSessionTakesTheClaudeLoginAndCommands(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.d.Secrets().Set("tok", []byte("login-value-77")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.SetLogin(r.ID, "claude", "claude-token", "tok"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	fake := filepath.Join(dir, "claude")
	// The guest adds the chat flags after the program, so the fake is a file.
	script := "#!/bin/sh\nprintf 'login=%s args=%s\\n' \"$CLAUDE_CODE_OAUTH_TOKEN\" \"$*\" >> " + out + "\nexec cat >> " + out + "\n"
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	old := sessionArgv
	t.Cleanup(func() { sessionArgv = old })
	sessionArgv = map[string][]string{"chat": {fake}, "shell": {"sh"}}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	e.runGuest(r.ID)
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })
	info, err := e.d.StartSession(ctx, r.ID, "chat", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.d.Input(r.ID, info.ID, []byte("raw input\n")); err != nil {
		t.Fatal(err)
	}
	if err := e.d.Chat(ctx, r.ID, info.ID, proto.ChatCmd{Op: proto.ChatSend, Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the chat gets the message", func() bool {
		b, _ := os.ReadFile(out)
		return bytes.Contains(b, []byte(`"content":"hello"`))
	})
	b, _ := os.ReadFile(out)
	if !bytes.Contains(b, []byte("login=login-value-77 args=-p --input-format stream-json")) || bytes.Contains(b, []byte("raw input")) {
		t.Fatalf("chat process saw:\n%s", b)
	}

	if err := e.d.Chat(ctx, r.ID, info.ID, proto.ChatCmd{Op: proto.ChatPerm, Request: "made-up", Allow: true}); !errors.Is(err, ErrChat) {
		t.Fatalf("answer to no request: %v", err)
	}
	if err := e.d.Chat(ctx, r.ID, info.ID, proto.ChatCmd{Op: proto.ChatMode, Mode: "bypassPermissions"}); !errors.Is(err, ErrChat) {
		t.Fatalf("bypass mode: %v", err)
	}
	sh, err := e.d.StartSession(ctx, r.ID, "shell", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.d.Chat(ctx, r.ID, sh.ID, proto.ChatCmd{Op: proto.ChatSend, Text: "x"}); !errors.Is(err, ErrChat) {
		t.Fatalf("chat command to a shell: %v", err)
	}
	audit, _ := os.ReadFile(e.p.Audit())
	if !bytes.Contains(audit, []byte(`"chat.perm"`)) || !bytes.Contains(audit, []byte(`"chat.mode"`)) || bytes.Contains(audit, []byte("hello")) || bytes.Contains(audit, []byte("login-value-77")) {
		t.Fatalf("audit log:\n%s", audit)
	}
}
