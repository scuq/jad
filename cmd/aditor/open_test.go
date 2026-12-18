package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// fakePath makes a PATH with one empty executable for each name.
func fakePath(t *testing.T, names ...string) string {
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	return dir
}

func TestBrowserCommand(t *testing.T) {
	const page = "/run/user/1000/aditor/open.html"
	dir := fakePath(t, "firefox", "xdg-open", "brave-browser", "vivaldi")
	got, err := browserCommand("", false, page)
	want := []string{filepath.Join(dir, "brave-browser"), "--app=file://" + page, "--class=aditor"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("app window: %q, %v", got, err)
	}
	if got, _ := browserCommand("", true, page); !slices.Equal(got, []string{filepath.Join(dir, "xdg-open"), page}) {
		t.Errorf("tab: %q", got)
	}
	if got, _ := browserCommand("vivaldi", false, page); len(got) == 0 || got[0] != filepath.Join(dir, "vivaldi") {
		t.Errorf("named: %q", got)
	}
	if _, err := browserCommand("missing", false, page); err == nil {
		t.Error("a missing named browser gives no error")
	}

	fakePath(t, "firefox")
	if got, err := browserCommand("", false, page); got != nil || err != nil {
		t.Errorf("no browser: %q, %v", got, err)
	}
}
