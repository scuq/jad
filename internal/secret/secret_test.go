package secret

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func opts(dir string) Options {
	return Options{
		KeyPath:    filepath.Join(dir, "config", "secret.key"),
		StorePath:  filepath.Join(dir, "config", "secrets.json"),
		GrantsPath: filepath.Join(dir, "state", "secret-grants.json"),
	}
}

func open(t *testing.T, o Options) *Manager {
	t.Helper()
	m, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	return m
}

func TestRoundTripAndModes(t *testing.T) {
	o := opts(t.TempDir())
	m := open(t, o)
	value := []byte("sk-test-value-0123456789")
	if err := m.Set("api.key", value); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{o.KeyPath, o.StorePath, o.GrantsPath} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: mode %o, want 600", p, fi.Mode().Perm())
		}
	}
	raw, _ := os.ReadFile(o.StorePath)
	if bytes.Contains(raw, value) {
		t.Fatal("the store file holds the plain value")
	}
	m2 := open(t, o)
	got, err := m2.Value("api.key")
	if err != nil || !bytes.Equal(got, value) {
		t.Fatalf("Value after reopen = %q, %v", got, err)
	}
	if l := m2.List(); len(l) != 1 || l[0].Size != len(value) {
		t.Fatalf("List = %+v", l)
	}
}

func TestWrongKeyAndChangedName(t *testing.T) {
	o := opts(t.TempDir())
	m := open(t, o)
	if err := m.Set("one", []byte("v1")); err != nil {
		t.Fatal(err)
	}
	m.Close()

	// A ciphertext under another name does not decrypt.
	raw, _ := os.ReadFile(o.StorePath)
	var f storeFile
	_ = json.Unmarshal(raw, &f)
	f.Secrets[0].Name = "two"
	changed, _ := json.Marshal(f)
	_ = os.WriteFile(o.StorePath, changed, 0o600)
	if _, err := New(o); err == nil {
		t.Fatal("New accepted a renamed ciphertext")
	}
	_ = os.WriteFile(o.StorePath, raw, 0o600)

	key := make([]byte, 32)
	_, _ = rand.Read(key)
	_ = os.WriteFile(o.KeyPath, key, 0o600)
	if _, err := New(o); err == nil {
		t.Fatal("New accepted a wrong key")
	}

	_ = os.Remove(o.KeyPath)
	if _, err := New(o); err == nil {
		t.Fatal("New made a new key for a store with secrets")
	}
}

func TestKeyMode(t *testing.T) {
	o := opts(t.TempDir())
	open(t, o).Close()
	_ = os.Chmod(o.KeyPath, 0o644)
	if _, err := New(o); err == nil {
		t.Fatal("New accepted a key that other users can read")
	}
}

func TestBadInput(t *testing.T) {
	m := open(t, opts(t.TempDir()))
	for _, name := range []string{"", ".hidden", "a b", "a/b", "x$", string(make([]byte, 65))} {
		if err := m.Set(name, []byte("v")); !errors.Is(err, ErrBadInput) {
			t.Errorf("Set(%q) = %v, want ErrBadInput", name, err)
		}
	}
	if err := m.Set("ok", nil); !errors.Is(err, ErrBadInput) {
		t.Errorf("empty value: %v", err)
	}
	if err := m.Set("ok", make([]byte, MaxValue+1)); !errors.Is(err, ErrBadInput) {
		t.Errorf("large value: %v", err)
	}
	if _, err := m.Grant("user", "r1", "missing", "5m", "user"); !errors.Is(err, ErrNoSecret) {
		t.Errorf("grant of a missing secret: %v", err)
	}
	_ = m.Set("ok", []byte("v"))
	if _, err := m.Grant("user", "r1", "ok", "2h", "user"); !errors.Is(err, ErrBadInput) {
		t.Errorf("bad lifetime: %v", err)
	}
}

func TestGrantExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := open(t, opts(t.TempDir()))
		var changes atomic.Int32
		m.opt.OnChange = func() { changes.Add(1) }
		_ = m.Set("tok", []byte("value"))
		if _, err := m.Read("r1", "tok"); !errors.Is(err, ErrNoGrant) {
			t.Fatalf("Read with no grant: %v", err)
		}
		g, err := m.Grant("user", "r1", "tok", "5m", "user")
		if err != nil {
			t.Fatal(err)
		}
		if v, err := m.Read("r1", "tok"); err != nil || string(v) != "value" {
			t.Fatalf("Read in the grant = %q, %v", v, err)
		}
		if _, err := m.Read("r2", "tok"); !errors.Is(err, ErrNoGrant) {
			t.Fatalf("another repo read the secret: %v", err)
		}
		time.Sleep(4 * time.Minute)
		if _, err := m.Extend("r1", g.ID, "5m"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(4 * time.Minute)
		if _, err := m.Read("r1", "tok"); err != nil {
			t.Fatalf("Read after Extend: %v", err)
		}
		before := changes.Load()
		time.Sleep(time.Minute + time.Second)
		synctest.Wait()
		if _, err := m.Read("r1", "tok"); !errors.Is(err, ErrNoGrant) {
			t.Fatalf("Read after the end: %v", err)
		}
		if len(m.Grants("r1")) != 0 || changes.Load() == before {
			t.Fatalf("the timer did not remove the grant: %+v", m.Grants("r1"))
		}
	})
}

func TestStopRemoveAndReload(t *testing.T) {
	o := opts(t.TempDir())
	m := open(t, o)
	_ = m.Set("a", []byte("1"))
	_ = m.Set("b", []byte("2"))
	if _, err := m.Grant("user", "r1", "a", "stop", "user"); err != nil {
		t.Fatal(err)
	}
	gb, _ := m.Grant("user", "r1", "b", "permanent", "user")
	if _, err := m.Grant("user", "r2", "a", "permanent", "user"); err != nil {
		t.Fatal(err)
	}
	m.EndRepo("r1")
	if g := m.Grants("r1"); len(g) != 1 || g[0].Name != "b" {
		t.Fatalf("after EndRepo: %+v", g)
	}
	if err := m.Remove("a"); err != nil {
		t.Fatal(err)
	}
	if g := m.Grants("r2"); len(g) != 0 {
		t.Fatalf("Remove kept a grant: %+v", g)
	}
	if err := m.Revoke("r2", gb.ID); !errors.Is(err, ErrNoGrant) {
		t.Fatalf("another repo revoked the grant: %v", err)
	}

	// A grant that ended while no daemon ran is gone after New.
	past := Grant{ID: "old", Repo: "r1", Name: "b", Until: time.Now().Add(-time.Minute), Source: "user"}
	gf := grantsFile{Version: fileVersion, Grants: append(m.Grants(""), past)}
	data, _ := json.Marshal(gf)
	m.Close()
	_ = os.WriteFile(o.GrantsPath, data, 0o600)
	m2 := open(t, o)
	if g := m2.Grants(""); len(g) != 1 || g[0].ID != gb.ID {
		t.Fatalf("after reload: %+v", g)
	}
	m2.KeepStopGrants(map[string]bool{})
	m2.RemoveRepo("r1")
	if g := m2.Grants(""); len(g) != 0 {
		t.Fatalf("after RemoveRepo: %+v", g)
	}
}

func TestResealAditor(t *testing.T) {
	o := opts(t.TempDir())
	m := open(t, o)
	if err := m.Set("login-claude", []byte("token")); err != nil {
		t.Fatal(err)
	}
	// Seal the entry as aditor did before ADR-012.
	m.mu.Lock()
	e := m.secrets["login-claude"]
	e.Data = m.aead.Seal(nil, e.Nonce, []byte("token"), legacyAAD("login-claude"))
	m.secrets["login-claude"] = e
	if err := m.saveStoreLocked(); err != nil {
		t.Fatal(err)
	}
	m.mu.Unlock()
	m.Close()

	var events []string
	o.Audit = func(_, action, _ string, _ map[string]any, _ error) { events = append(events, action) }
	m2 := open(t, o)
	if got, err := m2.Value("login-claude"); err != nil || string(got) != "token" {
		t.Fatalf("Value = %q, %v", got, err)
	}
	if len(events) == 0 || events[0] != "secret.reseal" {
		t.Fatalf("audit %v, want secret.reseal", events)
	}
	// The store now holds the jad seal: a second start reseals nothing.
	events = nil
	m3 := open(t, o)
	if got, err := m3.Value("login-claude"); err != nil || string(got) != "token" || len(events) != 0 {
		t.Fatalf("Value = %q, %v, audit %v", got, err, events)
	}
}
