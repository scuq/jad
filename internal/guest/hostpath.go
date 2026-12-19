package guest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// SetHostEnv prepares the environment of a guest on the host (ADR-014):
// RunDirEnv for creds and request, the directory runDir/bin with them first
// in PATH, and else the PATH of a login shell of the user. A systemd unit
// gets the short PATH of the user manager, without ~/.local/bin and the
// other directories of the profile, so claude, codex and the language
// servers would not be found.
func SetHostEnv(runDir string) {
	_ = os.Setenv(RunDirEnv, runDir)
	path := os.Getenv("PATH")
	if p := loginPath(); p != "" {
		path = p
	}
	_ = os.Setenv("PATH", filepath.Join(runDir, "bin")+string(os.PathListSeparator)+path)
}

// loginPath returns the PATH of a login shell of the user, or "".
func loginPath() string {
	shell := os.Getenv("SHELL")
	if !filepath.IsAbs(shell) {
		// launchd gives a job no SHELL. zsh is the login shell of macOS.
		shell = "/bin/bash"
		if runtime.GOOS == "darwin" {
			shell = "/bin/zsh"
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-lc", `printf '%s' "$PATH"`)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	// A profile can print text; the PATH is the last line.
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	p := strings.TrimSpace(lines[len(lines)-1])
	if !strings.Contains(p, "/") || strings.ContainsAny(p, " \t") {
		return ""
	}
	return p
}
