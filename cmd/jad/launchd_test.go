package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMacBrowser(t *testing.T) {
	// /Applications comes first, so only a host without it finds the
	// browser in the test home.
	if _, err := os.Stat("/Applications"); err == nil {
		t.Skip("this host has /Applications")
	}
	home := t.TempDir()
	if got := macBrowser(home); got != "" {
		t.Fatalf("macBrowser of an empty home = %q", got)
	}
	b := filepath.Join(home, "Applications", "Brave Browser.app", "Contents", "MacOS", "Brave Browser")
	if err := os.MkdirAll(filepath.Dir(b), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := macBrowser(home); got != b {
		t.Fatalf("macBrowser = %q, want %q", got, b)
	}
}
