package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsWSL(t *testing.T) {
	old := osRelease
	t.Cleanup(func() { osRelease = old })
	t.Setenv("WSL_DISTRO_NAME", "")
	osRelease = filepath.Join(t.TempDir(), "osrelease")
	for _, c := range []struct {
		release string
		want    bool
	}{
		{"6.6.87.2-microsoft-standard-WSL2\n", true},
		{"6.12.115+deb13.1-arm64\n", false},
	} {
		if err := os.WriteFile(osRelease, []byte(c.release), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := IsWSL(); got != c.want {
			t.Errorf("%q: %v", c.release, got)
		}
	}
	osRelease = filepath.Join(t.TempDir(), "missing")
	if IsWSL() {
		t.Error("no release file and no WSL_DISTRO_NAME gives true")
	}
	t.Setenv("WSL_DISTRO_NAME", "Ubuntu")
	if !IsWSL() {
		t.Error("WSL_DISTRO_NAME gives false")
	}
}
