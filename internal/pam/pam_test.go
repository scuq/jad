//go:build linux && cgo

package pam

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"testing"
)

// The tests use their own PAM directory with pam_permit and pam_deny. They
// never run the PAM stack of the host, so they cannot count a failure
// against a real account.
func TestAuthenticateWithOwnStack(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("permit", "auth required pam_permit.so\naccount required pam_permit.so\n")
	write("deny", "auth required pam_deny.so\naccount required pam_permit.so\n")
	write("noaccount", "auth required pam_permit.so\naccount required pam_deny.so\n")
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}

	if err := Authenticate("permit", dir, u.Username, []byte("x")); err != nil {
		t.Fatalf("permit: %v", err)
	}
	var f *Failure
	err = Authenticate("deny", dir, u.Username, []byte("x"))
	if !errors.As(err, &f) || f.Account {
		t.Fatalf("deny: %v", err)
	}
	err = Authenticate("noaccount", dir, u.Username, []byte("x"))
	if !errors.As(err, &f) || !f.AccountRefused() {
		t.Fatalf("noaccount: %v", err)
	}
	err = Authenticate("permit", dir, u.Username, []byte("a\x00b"))
	if !errors.As(err, &f) {
		t.Fatalf("NUL byte: %v", err)
	}
}
