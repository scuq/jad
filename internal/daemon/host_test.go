package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/scuq/jad/internal/guest"
	"github.com/scuq/jad/internal/podman"
	"github.com/scuq/jad/internal/proto"
	"github.com/scuq/jad/internal/registry"
)

// fakeHost is a HostRunner whose units are only names. The test runs the
// guest itself.
type fakeHost struct {
	mu      sync.Mutex
	pid     int
	running map[string]bool
	argv    [][]string
	env     [][]string
	program string // overrides the program of the last Start
}

func (f *fakeHost) Start(_ context.Context, unit string, argv, env []string, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running[unit] = true
	f.argv = append(f.argv, argv)
	f.env = append(f.env, env)
	return nil
}

func (f *fakeHost) State(_ context.Context, unit string) (bool, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running[unit] {
		return true, f.pid, nil
	}
	return false, 0, nil
}

func (f *fakeHost) Stop(_ context.Context, unit string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.running, unit)
	return nil
}

func (f *fakeHost) List(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for u := range f.running {
		out = append(out, u)
	}
	return out, nil
}

func (f *fakeHost) Program(_ context.Context, unit string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.program != "" {
		return f.program, nil
	}
	if !f.running[unit] || len(f.argv) == 0 {
		return "", nil
	}
	return f.argv[len(f.argv)-1][0], nil
}

func TestParseExecStart(t *testing.T) {
	out := "ExecStart={ path=/s/guest/jad-guest-4ffc97ecc4852105 ; argv[]=/s/guest/jad-guest-4ffc97ecc4852105 run-host /r /w ; ignore_errors=no }\n"
	if got := parseExecStart(out); got != "/s/guest/jad-guest-4ffc97ecc4852105" {
		t.Errorf("parseExecStart = %q", got)
	}
	if got := parseExecStart("ExecStart=\n"); got != "" {
		t.Errorf("parseExecStart of an empty unit = %q", got)
	}
	if got := parseLaunchdProgram("gui/501/io.jad.host-x = {\n\tstate = running\n\tprogram = /s/jad-guest-ab\n}"); got != "/s/jad-guest-ab" {
		t.Errorf("parseLaunchdProgram = %q", got)
	}
}

func TestHostRepo(t *testing.T) {
	e := newEnv(t, os.Getpid())
	h := &fakeHost{pid: os.Getpid(), running: map[string]bool{}}
	e.d.opt.Host = h
	ctx := context.Background()
	r, created, err := e.d.AddRepoAs(e.repo, true)
	if err != nil || !created || !r.Host {
		t.Fatalf("AddRepoAs = %+v, %v, %v", r, created, err)
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if len(e.rt.Created) != 0 {
		t.Fatal("a host repo made a container")
	}
	dir := e.p.Instance(r.ID)
	if len(h.argv) != 1 || !slices.Equal(h.argv[0][1:], []string{"run-host", dir, r.Path}) {
		t.Fatalf("argv %v", h.argv)
	}
	if target, err := os.Readlink(filepath.Join(dir, "bin", "creds")); err != nil || target != e.d.guestPath {
		t.Fatalf("creds link %q, %v", target, err)
	}

	g := guest.New(guest.HostConfig(dir, r.Path))
	go func() { _ = g.Run() }()
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })
	st, err := e.d.StatusOf(ctx, r.ID)
	if err != nil || st.State != "running" || st.Container != HostUnit(r.ID) || !st.Host || st.GuestOld {
		t.Fatalf("status %+v, %v", st, err)
	}
	// A unit that an older build started runs another guest binary.
	h.mu.Lock()
	h.program = filepath.Join(filepath.Dir(e.d.guestPath), "jad-guest-0123456789abcdef")
	h.mu.Unlock()
	if st, _ = e.d.StatusOf(ctx, r.ID); !st.GuestOld {
		t.Errorf("an older host guest is not marked: %+v", st)
	}
	h.mu.Lock()
	h.program = ""
	h.mu.Unlock()

	// The daemon gives a host repo no stored login, and the guest refuses
	// to touch the home of the user.
	e.d.loginMu.Lock()
	e.d.logins["claude"] = registry.Login{Kind: "claude-oauth", Secret: "x"}
	e.d.loginMu.Unlock()
	if _, _, ok := e.d.loginOf(r, "claude"); ok {
		t.Error("a host repo got a stored login")
	}
	c, err := e.d.guest(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Call(ctx, proto.MHomeWrite, proto.HomeWrite{Path: ".x", Data: []byte("x")}, nil); err == nil {
		t.Error("the guest on the host wrote into the home")
	}
	if _, err := e.d.GrantFolder(ctx, r.ID, e.repo, false, "1h"); !errors.Is(err, ErrHostRepo) {
		t.Errorf("folder grant: %v", err)
	}
	if _, err := e.d.StartLoginRun(ctx, r.ID, "claude"); !errors.Is(err, ErrHostRepo) {
		t.Errorf("login run: %v", err)
	}

	if err := e.d.RemoveRepo(ctx, r.ID, true); !errors.Is(err, ErrRunning) {
		t.Fatalf("remove of a running host repo: %v", err)
	}
	if err := e.d.Stop(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.d.StatusOf(ctx, r.ID); st.State != "stopped" {
		t.Fatalf("state after stop: %s", st.State)
	}
	if err := e.d.RemoveRepo(ctx, r.ID, true); err != nil {
		t.Fatal(err)
	}
	if len(e.rt.Volumes) != 0 {
		t.Errorf("a host repo removed volumes %v", e.rt.Volumes)
	}
}

func TestHostRepoReconcile(t *testing.T) {
	e := newEnv(t, os.Getpid())
	h := &fakeHost{pid: os.Getpid(), running: map[string]bool{}}
	e.d.opt.Host = h
	ctx := context.Background()
	r, _, err := e.d.AddRepoAs(e.repo, true)
	if err != nil {
		t.Fatal(err)
	}
	h.running[HostUnit(r.ID)] = true
	if err := e.d.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	g := guest.New(guest.HostConfig(e.p.Instance(r.ID), r.Path))
	go func() { _ = g.Run() }()
	waitFor(t, "guest connects after reconcile", func() bool { return e.connected(t, r.ID) })
}

func TestHostUnitRepo(t *testing.T) {
	for unit, want := range map[string]string{
		HostUnit("0123456789ab"):         "0123456789ab",
		"jad-host-0123456789ab":          "0123456789ab",
		"jad-host-short.service":         "",
		"other-0123456789ab.service":     "",
		"jad-host-0123456789abc.service": "",
	} {
		if got := hostUnitRepo(unit); got != want {
			t.Errorf("hostUnitRepo(%q) = %q, want %q", unit, got, want)
		}
	}
}

// TestHostOnly: a daemon without containers (ADR-015) adds host repos and
// refuses container repos.
func TestHostOnly(t *testing.T) {
	e := newEnv(t, os.Getpid())
	e.d.opt.Runtime = podman.None{}
	e.d.opt.Host = &fakeHost{pid: os.Getpid(), running: map[string]bool{}}
	if _, _, err := e.d.AddRepoAs(e.repo, false); !errors.Is(err, podman.ErrNoContainers) {
		t.Fatalf("container repo: err = %v, want ErrNoContainers", err)
	}
	if _, created, err := e.d.AddRepoAs(e.repo, true); err != nil || !created {
		t.Fatalf("host repo: %v", err)
	}
	if _, err := e.d.Status(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := e.d.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
}
