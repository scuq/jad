package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/scuq/jad/internal/tlsca"
)

func TestFirefoxDBsTakesOnlyProfilesWithADatabase(t *testing.T) {
	home := t.TempDir()
	for _, f := range []string{
		".mozilla/firefox/a.default/cert9.db",
		".mozilla/firefox/b.new/prefs.js",
		"snap/firefox/common/.mozilla/firefox/c.snap/cert9.db",
	} {
		p := filepath.Join(home, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		filepath.Join(home, ".mozilla/firefox/a.default"),
		filepath.Join(home, "snap/firefox/common/.mozilla/firefox/c.snap"),
	}
	if got := firefoxDBs(home); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestTrustCAReplacesTheEntry(t *testing.T) {
	if _, err := exec.LookPath("certutil"); err != nil {
		t.Skip("no certutil")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	ca1, err := tlsca.Load(filepath.Join(t.TempDir(), "tls"))
	if err != nil {
		t.Fatal(err)
	}
	ca2, err := tlsca.Load(filepath.Join(t.TempDir(), "tls"))
	if err != nil {
		t.Fatal(err)
	}
	db := chromiumDB(home)
	if n := trustCA(ca1.CertPath()); n != 1 {
		t.Fatalf("trusted in %d databases, want 1", n)
	}
	if !caTrusted(db, ca1.CertPath()) {
		t.Fatal("the first CA is not trusted")
	}
	if n := trustCA(ca2.CertPath()); n != 1 {
		t.Fatalf("trusted in %d databases, want 1", n)
	}
	if !caTrusted(db, ca2.CertPath()) || caTrusted(db, ca1.CertPath()) {
		t.Fatal("the second CA did not replace the first")
	}
	out, err := exec.Command("certutil", "-L", "-d", "sql:"+db).Output()
	if err != nil {
		t.Fatal(err)
	}
	if c := strings.Count(string(out), caNick+" "); c != 1 {
		t.Fatalf("%d entries %q, want 1:\n%s", c, caNick, out)
	}
}
