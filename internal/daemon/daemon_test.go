package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/scuq/jad/internal/folder"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/scuq/jad/internal/guest"
	"github.com/scuq/jad/internal/paths"
	"github.com/scuq/jad/internal/podman"
	"github.com/scuq/jad/internal/proto"
	"github.com/scuq/jad/internal/registry"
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
	g := guest.New(guest.Config{CtlSocket: filepath.Join(e.p.Instance(id), "ctl.sock"), FwdSocket: filepath.Join(e.p.Instance(id), "fwd.sock"), Home: e.guestHome(id)})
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
		"dst=/run/jad,ro", "dst=/usr/local/bin/jad-guest,ro",
		"dst=/work/.git/hooks,ro", "dst=/work/.git/config,ro",
		"type=volume,src=jad-home-" + r.ID + ",dst=/home/jad",
	} {
		if !strings.Contains(argv, want) {
			t.Errorf("argv has no %q:\n%s", want, argv)
		}
	}

	e.runGuest(r.ID)
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })
	info, err := e.d.StartSession(ctx, r.ID, "shell", 80, 24, "")
	if err != nil || !info.Running {
		t.Fatalf("StartSession = %+v, %v", info, err)
	}
	if _, err := e.d.StartSession(ctx, r.ID, "rm -rf", 80, 24, ""); err != ErrBadKind {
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
	if err == nil || !strings.Contains(err.Error(), "jad image build") {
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
		if _, err := e.d.StartSession(ctx, r.ID, kind, 80, 24, ""); err != nil {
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
	if _, err := e.d.StartSession(ctx, r.ID, "claude", 80, 24, ""); !errors.Is(err, ErrNoLogin) || !strings.Contains(err.Error(), `"tok"`) {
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
	if st.RunSkills != "on" || st.NoSkills || st.GuestOld {
		t.Errorf("status %+v", st)
	}
	// A container of an older build has another guest hash.
	e.rt.Containers[st.Container].Labels[podman.LabelGuest] = "0123456789abcdef"
	if st, _ = e.d.StatusOf(ctx, r.ID); !st.GuestOld {
		t.Errorf("an older guest is not marked: %+v", st)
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

func TestSetChatMode(t *testing.T) {
	e := newEnv(t, os.Getpid())
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	if r.StartChatMode() != "auto" {
		t.Fatalf("mode of a new repo = %q", r.StartChatMode())
	}
	for _, bad := range []string{"bypassPermissions", "dontAsk", ""} {
		if _, err := e.d.SetChatMode(r.ID, bad); !errors.Is(err, registry.ErrBadChatMode) {
			t.Errorf("mode %q: %v", bad, err)
		}
	}
	if code, body := e.call(t, "PUT", "/v1/repos/"+r.ID+"/chat-mode", `{"mode":"plan"}`); code != 200 || !strings.Contains(body, `"chat_mode":"plan"`) {
		t.Fatalf("PUT chat-mode = %d %s", code, body)
	}
	if code, _ := e.call(t, "PUT", "/v1/repos/"+r.ID+"/chat-mode", `{"mode":"bypassPermissions"}`); code != 400 {
		t.Fatalf("PUT bypassPermissions = %d", code)
	}
	st, err := e.d.StatusOf(context.Background(), r.ID)
	if err != nil || st.StartChatMode() != "plan" {
		t.Fatalf("status = %+v, %v", st, err)
	}
	audit, _ := os.ReadFile(e.p.Audit())
	if !bytes.Contains(audit, []byte(`"repo.chatmode"`)) {
		t.Fatalf("audit log:\n%s", audit)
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

func TestShareAnotherRepoReadOnlyWithAnEnd(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	a, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(e.p.Home, "other")
	_ = os.MkdirAll(filepath.Join(other, "src"), 0o700)
	if _, _, err := e.d.AddRepo(other); err != nil {
		t.Fatal(err)
	}
	if err := e.d.Start(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.GrantFolder(ctx, a.ID, other, true, "1h"); !errors.Is(err, folder.ErrRefused) {
		t.Errorf("a writable grant of another repo: %v", err)
	}
	if _, err := e.d.GrantFolder(ctx, a.ID, other, false, "permanent"); !errors.Is(err, folder.ErrRefused) {
		t.Errorf("a permanent grant of another repo: %v", err)
	}
	g, err := e.d.GrantFolder(ctx, a.ID, other, false, "1h")
	if err != nil {
		t.Fatal(err)
	}
	mp := filepath.Join(e.p.Folders(a.ID), "other")
	if g.Shared != other || g.Write || !e.mt.M[mp].ReadOnly || e.mt.Src[mp] != other {
		t.Fatalf("grant %+v, mounts %+v", g, e.mt.M)
	}
	if _, err := e.d.Folders().Extend(a.ID, g.ID, "permanent"); !errors.Is(err, folder.ErrRefused) {
		t.Errorf("extend to permanent: %v", err)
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
	info, err := e.d.StartSession(ctx, r.ID, "chat", 80, 24, "")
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
	if !bytes.Contains(b, []byte("login=login-value-77 args=--plugin-dir ")) || !bytes.Contains(b, []byte("/.local/share/jad/claude-plugin -p --input-format stream-json")) || bytes.Contains(b, []byte("raw input")) {
		t.Fatalf("chat process saw:\n%s", b)
	}
	if !bytes.Contains(b, []byte("--permission-mode auto")) {
		t.Fatalf("a new chat does not start in auto:\n%s", b)
	}

	if err := e.d.Chat(ctx, r.ID, info.ID, proto.ChatCmd{Op: proto.ChatPerm, Request: "made-up", Allow: true}); !errors.Is(err, ErrChat) {
		t.Fatalf("answer to no request: %v", err)
	}
	if err := e.d.Chat(ctx, r.ID, info.ID, proto.ChatCmd{Op: proto.ChatMode, Mode: "bypassPermissions"}); !errors.Is(err, ErrChat) {
		t.Fatalf("bypass mode: %v", err)
	}
	sh, err := e.d.StartSession(ctx, r.ID, "shell", 80, 24, "")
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

// call sends one request to the handler and returns the code and the body.
func (e *env) call(t *testing.T, method, path, body string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	e.d.Handler().ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec.Code, rec.Body.String()
}

// The compose options and the files of a chat reach the guest; the audit
// log gets the options and the count, size and types of the files only
// (ADR-011).
func TestChatComposeOptions(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	fake := filepath.Join(dir, "claude")
	// The fake answers initialize with one model, then keeps stdin.
	init := `{"type":"control_response","response":{"subtype":"success","request_id":"jad-1","response":{"models":[{"value":"sonnet","resolvedModel":"claude-sonnet-5-5","displayName":"Sonnet 5.5","supportsEffort":true,"supportedEffortLevels":["low","high"],"supportsAutoMode":true}],"current_permission_mode":"default"}}}`
	script := "#!/bin/sh\nprintf 'args=%s\\n' \"$*\" >> " + out + "\necho '" + init + "'\nexec cat >> " + out + "\n"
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

	if code, body := e.call(t, "GET", "/v1/status", ""); code != 200 || !strings.Contains(body, `"proto":3`) {
		t.Fatalf("status %d %s", code, body)
	}
	// No transcripts yet: an empty list, not null.
	if code, body := e.call(t, "GET", "/v1/repos/"+r.ID+"/chats", ""); code != 200 || body != "[]\n" {
		t.Fatalf("chats %d %q", code, body)
	}
	if code, _ := e.call(t, "GET", "/v1/repos/nope/chats", ""); code != 404 {
		t.Fatalf("chats of an unknown repo: %d", code)
	}

	info, err := e.d.StartSession(ctx, r.ID, "chat", 80, 24, "")
	if err != nil {
		t.Fatal(err)
	}
	base := "/v1/repos/" + r.ID + "/sessions/" + strconv.Itoa(int(info.ID)) + "/chat"
	waitFor(t, "the model list", func() bool {
		code, body := e.call(t, "GET", base, "")
		return code == 200 && strings.Contains(body, `"value":"sonnet"`)
	})
	if code, _ := e.call(t, "GET", "/v1/repos/"+r.ID+"/sessions/x/chat", ""); code != 404 {
		t.Fatalf("state of a bad session number: %d", code)
	}

	png := append([]byte("\x89PNG\r\n\x1a\n"), []byte("pixeldata-91")...)
	for _, cmd := range []proto.ChatCmd{
		{Op: proto.ChatModel, Model: "sonnet"},
		{Op: proto.ChatEffort, Effort: "high"},
		{Op: proto.ChatUltracode, On: true},
		{Op: proto.ChatSend, Text: "plain-text-55"},
		{Op: proto.ChatSend, Text: "hello-text-77", Files: []proto.ChatFile{
			{Name: "secret-name.png", MediaType: "image/png", Data: png},
			{Name: "b.txt", MediaType: "text/plain", Data: []byte("note-body-33")},
			{Name: "c.txt", MediaType: "text/plain", Data: []byte("x")},
		}},
	} {
		if err := e.d.Chat(ctx, r.ID, info.ID, cmd); err != nil {
			t.Fatalf("%s: %v", cmd.Op, err)
		}
	}
	waitFor(t, "the chat gets the commands", func() bool {
		b, _ := os.ReadFile(out)
		return bytes.Contains(b, []byte("hello-text-77"))
	})
	b, _ := os.ReadFile(out)
	for _, want := range []string{
		`"subtype":"set_model"`, `"effortLevel":"high"`, `"ultracode":true`, `"type":"image"`, `"title":"b.txt"`,
		`"data":"note-body-33"`,
	} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("the chat got no %s:\n%s", want, b)
		}
	}
	if err := e.d.Chat(ctx, r.ID, info.ID, proto.ChatCmd{Op: proto.ChatEffort, Effort: "auto"}); !errors.Is(err, ErrChat) {
		t.Fatalf("effort auto: %v", err)
	}
	// A refused file and a long value do not reach the audit log.
	if err := e.d.Chat(ctx, r.ID, info.ID, proto.ChatCmd{Op: proto.ChatSend, Text: "x", Files: []proto.ChatFile{
		{Name: "salary-jane-doe.pdf", MediaType: "application/pdf", Data: []byte("no magic")},
	}}); !errors.Is(err, ErrChat) || strings.Contains(err.Error(), "salary") {
		t.Fatalf("a refused file: %v", err)
	}
	long := strings.Repeat("long-value-", 1000)
	for _, cmd := range []proto.ChatCmd{
		{Op: proto.ChatMode, Mode: long}, {Op: proto.ChatEffort, Effort: long}, {Op: proto.ChatModel, Model: long},
	} {
		if err := e.d.Chat(ctx, r.ID, info.ID, cmd); !errors.Is(err, ErrChat) || strings.Contains(err.Error(), "long-value") {
			t.Fatalf("%s with a long value: %v", cmd.Op, err)
		}
	}

	audit, _ := os.ReadFile(e.p.Audit())
	for _, want := range []string{`"chat.model"`, `"chat.effort"`, `"chat.ultracode"`, `"files":3`, `"bytes":33`, `"types":["image/png","text/plain"]`} {
		if !bytes.Contains(audit, []byte(want)) {
			t.Errorf("audit log has no %s:\n%s", want, audit)
		}
	}
	if bytes.Contains(audit, []byte(strings.Repeat("long-value-", 10))) {
		t.Error("audit log holds a long value")
	}
	for _, bad := range []string{"secret-name", "hello-text", "plain-text", "pixeldata", "note-body", "b.txt", "salary"} {
		if bytes.Contains(audit, []byte(bad)) {
			t.Errorf("audit log holds %q", bad)
		}
	}
	if n := bytes.Count(audit, []byte(`"chat.send"`)); n != 2 {
		t.Fatalf("%d chat.send records", n)
	}

	// The chat route takes a body over the default limit; other routes do not.
	big := `{"op":"send","text":"padded-77"` + strings.Repeat(" ", 1536<<10) + `}`
	if code, body := e.call(t, "POST", base, big); code != 204 {
		t.Fatalf("a chat body of 1.5 MiB: %d %s", code, body)
	}
	if code, _ := e.call(t, "POST", "/v1/repos", `{"path":"x"`+strings.Repeat(" ", 1536<<10)+`}`); code != 400 && code != 413 {
		t.Fatalf("a large body to another route: %d", code)
	}
	// A command over one frame is refused before the guest.
	huge, _ := json.Marshal(map[string]any{"op": "send", "text": "huge-88", "files": []proto.ChatFile{
		{Name: "a.png", MediaType: "image/png", Data: append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 800<<10)...)},
	}})
	if code, body := e.call(t, "POST", base, string(huge)); code != 400 || !strings.Contains(body, "too large") {
		t.Fatalf("a command over one frame: %d %s", code, body)
	}
	if code, _ := e.call(t, "POST", base, `{"op":"send","text":"x","bogus":1}`); code != 400 {
		t.Fatalf("an unknown field: %d", code)
	}
	time.Sleep(100 * time.Millisecond)
	if b, _ := os.ReadFile(out); bytes.Contains(b, []byte("huge-88")) {
		t.Fatal("the guest got the command over one frame")
	}
}

// A chat resumes a past chat of the session directory (ADR-011).
func TestChatResume(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	fake := filepath.Join(dir, "claude")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nprintf 'args=%s\\n' \"$*\" >> "+out+"\nexec cat >/dev/null\n"), 0o700); err != nil {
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

	const id = "d1c56b55-49c0-4952-9506-610438b0027b"
	path := "/v1/repos/" + r.ID + "/sessions"
	for _, tc := range []struct {
		body, want string
	}{
		{`{"kind":"shell","cols":80,"rows":24,"resume":"` + id + `"}`, "resume needs kind chat"},
		{`{"kind":"chat","cols":80,"rows":24,"resume":"../x"}`, "not the id of a past chat"},
		{`{"kind":"chat","cols":80,"rows":24,"resume":"` + id + `"}`, "no past chat"},
	} {
		if code, body := e.call(t, "POST", path, tc.body); code != 400 || !strings.Contains(body, tc.want) {
			t.Errorf("%s: %d %s", tc.body, code, body)
		}
	}

	slug := strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			return c
		}
		return '-'
	}, e.repo)
	tdir := filepath.Join(e.guestHome(r.ID), ".claude", "projects", slug)
	if err := os.MkdirAll(tdir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("../guest/testdata/chat-transcript.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tdir, id+".jsonl"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	code, body := e.call(t, "GET", "/v1/repos/"+r.ID+"/chats", "")
	if code != 200 || !strings.Contains(body, `"title":"Kiwi memory test"`) || strings.Contains(body, `"open"`) {
		t.Fatalf("chats %d %s", code, body)
	}

	code, body = e.call(t, "POST", path, `{"kind":"chat","cols":80,"rows":24,"resume":"`+id+`"}`)
	if code != 201 || !strings.Contains(body, `"--resume","`+id+`"`) {
		t.Fatalf("resume %d %s", code, body)
	}
	var info proto.SessionInfo
	_ = json.Unmarshal([]byte(body), &info)
	code, body = e.call(t, "GET", "/v1/repos/"+r.ID+"/chats", "")
	if code != 200 || !strings.Contains(body, `"open":`+strconv.Itoa(int(info.ID))) {
		t.Fatalf("chats after resume %d %s", code, body)
	}
	if code, body := e.call(t, "POST", path, `{"kind":"chat","cols":80,"rows":24,"resume":"`+id+`"}`); code != 400 || !strings.Contains(body, "is open in session") {
		t.Fatalf("second resume %d %s", code, body)
	}
	audit, _ := os.ReadFile(e.p.Audit())
	if n := bytes.Count(audit, []byte(`"chat.resume"`)); n != 5 || !bytes.Contains(audit, []byte(`"resume":"`+id+`"`)) || bytes.Contains(audit, []byte(`../x`)) {
		t.Fatalf("%d chat.resume records:\n%s", n, audit)
	}
	if bytes.Contains(audit, []byte("kiwi")) {
		t.Fatal("the audit log holds chat text")
	}
}
