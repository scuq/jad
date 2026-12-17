package daemon

import (
	"bytes"
	"context"
	"encoding/json"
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
	"github.com/scuq/aditor/internal/registry"
)

type env struct {
	d    *Daemon
	rt   *podman.Fake
	p    paths.Paths
	repo string // a directory below the home directory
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
	d, err := New(Options{Paths: p, Runtime: rt, SessionDir: repo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return &env{d: d, rt: rt, p: p, repo: repo}
}

// runGuest starts a guest in the test process. Its peer process ID is the
// one of the test.
func (e *env) runGuest(id string) {
	g := guest.New(guest.Config{CtlSocket: filepath.Join(e.p.Instance(id), "ctl.sock")})
	go func() { _ = g.Run() }()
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
	d2, err := New(Options{Paths: e.p, Runtime: e.rt})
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
