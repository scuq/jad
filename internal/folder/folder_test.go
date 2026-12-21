package folder

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func newManager(t *testing.T, home string, onEnd func(string)) *Manager {
	t.Helper()
	m, err := New(Options{
		Path: filepath.Join(t.TempDir(), "folders.json"), Home: home,
		Deny: append(DefaultDeny(home), filepath.Join(home, ".config/jad")), OnEnd: onEnd,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	return m
}

func TestCheck(t *testing.T) {
	home := t.TempDir()
	for _, d := range []string{"data/sub", ".ssh", ".config/jad", "repo/inner", "other"} {
		_ = os.MkdirAll(filepath.Join(home, d), 0o700)
	}
	_ = os.WriteFile(filepath.Join(home, "file"), nil, 0o600)
	_ = os.Symlink(filepath.Join(home, ".ssh"), filepath.Join(home, "data/keys"))
	m := newManager(t, home, nil)
	repos := []string{filepath.Join(home, "repo")}

	got, err := m.Check(filepath.Join(home, "data/sub"), repos)
	if err != nil || got != filepath.Join(home, "data/sub") {
		t.Fatalf("Check(data/sub) = %q, %v", got, err)
	}
	for _, p := range []string{
		home,                              // the home directory itself
		filepath.Dir(home),                // above it
		filepath.Join(home, ".ssh"),       // denied
		filepath.Join(home, "data/keys"),  // a link to a denied directory
		filepath.Join(home, ".config"),    // holds a denied directory
		filepath.Join(home, "repo"),       // the repo
		filepath.Join(home, "repo/inner"), // in the repo
		filepath.Join(home, "file"),       // no directory
		filepath.Join(home, "none"),       // does not exist
		"data/sub",                        // relative
		"/etc",
	} {
		if _, err := m.Check(p, repos); !errors.Is(err, ErrRefused) {
			t.Errorf("Check(%s) = %v, want ErrRefused", p, err)
		}
	}
}

func TestCheckShare(t *testing.T) {
	home := t.TempDir()
	for _, d := range []string{"a/src", "b/src", "data", "group/c"} {
		_ = os.MkdirAll(filepath.Join(home, d), 0o700)
	}
	m := newManager(t, home, nil)
	a, b := filepath.Join(home, "a"), filepath.Join(home, "b")
	repos := []string{a, b, filepath.Join(home, "group/c")}

	for path, want := range map[string]string{b: b, filepath.Join(b, "src"): b, filepath.Join(home, "data"): ""} {
		real, shared, err := m.CheckShare(path, a, repos)
		if err != nil || real != path || shared != want {
			t.Errorf("CheckShare(%s) = %q, %q, %v", path, real, shared, err)
		}
	}
	for _, p := range []string{a, filepath.Join(a, "src"), filepath.Join(home, "group"), home} {
		if _, _, err := m.CheckShare(p, a, repos); !errors.Is(err, ErrRefused) {
			t.Errorf("CheckShare(%s) = %v, want ErrRefused", p, err)
		}
	}
}

func TestGrantSharedHasAnEnd(t *testing.T) {
	m := newManager(t, t.TempDir(), nil)
	if _, err := m.GrantShared("r1", "/h/b", "/h/b", "permanent"); !errors.Is(err, ErrRefused) {
		t.Fatalf("permanent: %v", err)
	}
	g, err := m.GrantShared("r1", "/h/b", "/h/b", "1h")
	if err != nil || g.Write || g.Shared != "/h/b" || g.Until.IsZero() {
		t.Fatalf("grant %+v, %v", g, err)
	}
	if _, err := m.Extend("r1", g.ID, "permanent"); !errors.Is(err, ErrRefused) {
		t.Errorf("extend to permanent: %v", err)
	}
	if e, err := m.Extend("r1", g.ID, "stop"); err != nil || e.Shared != "/h/b" || !e.UntilStop {
		t.Errorf("extend to stop: %+v, %v", e, err)
	}
}

func TestNameAndGrant(t *testing.T) {
	if n := Name("/home/a/.my dir;rm"); n != "my_dir_rm" {
		t.Errorf("Name = %q", n)
	}
	if n := Name("/..."); n != "folder" {
		t.Errorf("Name = %q", n)
	}
	m := newManager(t, t.TempDir(), nil)
	a, _ := m.Grant("r1", "/h/x/data", false, "1h")
	b, _ := m.Grant("r1", "/h/y/data", true, "stop")
	c, _ := m.Grant("r2", "/h/x/data", false, "permanent")
	if a.Name != "data" || b.Name != "data-2" || c.Name != "data" {
		t.Fatalf("names %q %q %q", a.Name, b.Name, c.Name)
	}
	again, err := m.Grant("r1", "/h/x/data", true, "5m")
	if err != nil || again.ID != a.ID || again.Name != "data" || !again.Write {
		t.Fatalf("second grant = %+v, %v", again, err)
	}
	if _, err := m.Grant("r1", "/h/z", false, "forever"); !errors.Is(err, ErrBadInput) {
		t.Fatalf("bad lifetime: %v", err)
	}
	m.EndRepo("r1")
	if g := m.Grants("r1"); len(g) != 1 || g[0].ID != a.ID {
		t.Fatalf("after EndRepo: %+v", g)
	}
	if err := m.Revoke("r2", a.ID); !errors.Is(err, ErrNoGrant) {
		t.Fatalf("revoke of another repo: %v", err)
	}
	m2, err := New(Options{Path: m.opt.Path, Home: m.opt.Home})
	if err != nil || len(m2.Grants("")) != 2 {
		t.Fatalf("reload: %+v, %v", m2.Grants(""), err)
	}
	m2.Close()
}

func TestExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var ended atomic.Int32
		m := newManager(t, t.TempDir(), func(string) { ended.Add(1) })
		if _, err := m.Grant("r1", "/h/a", false, "5m"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(4 * time.Minute)
		synctest.Wait()
		if len(m.Grants("r1")) != 1 || ended.Load() != 0 {
			t.Fatal("the grant ended early")
		}
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if len(m.Grants("r1")) != 0 || ended.Load() != 1 {
			t.Fatalf("after the end: %d grants, %d ends", len(m.Grants("r1")), ended.Load())
		}
	})
}

func TestSync(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "folders")
	f := NewFake()
	ro := Grant{ID: "a", Path: "/src/a", Name: "a"}
	rw := Grant{ID: "b", Path: "/src/b", Name: "b", Write: true}
	failed, err := Sync(ctx, f, dir, []Grant{ro, rw})
	if err != nil || len(failed) != 0 {
		t.Fatalf("Sync = %v, %v", failed, err)
	}
	if !f.M[dir].Shared || !f.M[dir+"/a"].ReadOnly || f.M[dir+"/b"].ReadOnly || f.Src[dir+"/b"] != "/src/b" {
		t.Fatalf("mounts = %+v", f.M)
	}
	// A change of the access mounts again; an ended grant goes.
	ro.Write = true
	if _, err := Sync(ctx, f, dir, []Grant{ro}); err != nil {
		t.Fatal(err)
	}
	if f.M[dir+"/a"].ReadOnly || len(f.M) != 2 {
		t.Fatalf("after the change: %+v", f.M)
	}
	if _, err := os.Stat(dir + "/b"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("mount point of the ended grant: %v", err)
	}
	// A read-only mount that comes out writable is removed.
	f2 := NewFake()
	f2.IgnoreReadOnly = true
	failed, _ = Sync(ctx, f2, dir, []Grant{{ID: "c", Path: "/src/c", Name: "c"}})
	if !errors.Is(failed["c"], ErrNotReadOnly) || len(f2.M) != 1 {
		t.Fatalf("old util-linux: %v, %+v", failed, f2.M)
	}
}
