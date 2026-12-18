package guest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinkSkills(t *testing.T) {
	skills, home := t.TempDir(), t.TempDir()
	claude := filepath.Join(skills, "claude")
	if err := os.Mkdir(claude, 0o755); err != nil {
		t.Fatal(err)
	}
	// The agent has its own ~/.agents/skills, which stays.
	own := filepath.Join(home, ".agents", "skills")
	if err := os.MkdirAll(filepath.Join(skills, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(own, 0o700); err != nil {
		t.Fatal(err)
	}
	errs := linkSkills(skills, home)
	if len(errs) != 1 {
		t.Errorf("errors %v, want one for the own directory", errs)
	}
	dst := filepath.Join(home, ".claude", "skills")
	if target, err := os.Readlink(dst); err != nil || target != claude {
		t.Fatalf("link %q, %v", target, err)
	}
	if fi, err := os.Lstat(own); err != nil || !fi.IsDir() {
		t.Error("the own directory of the agent changed")
	}
	// A second start keeps the link.
	if errs := linkSkills(skills, home); len(errs) != 1 {
		t.Errorf("second start: %v", errs)
	}
	// Without the mount, the link of the guest goes.
	if err := os.Remove(claude); err != nil {
		t.Fatal(err)
	}
	linkSkills(skills, home)
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Errorf("the link stayed: %v", err)
	}
	if _, err := os.Lstat(own); err != nil {
		t.Error("the own directory went")
	}
}
