package guest

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// hostShell is the login shell of the user for a guest on the host, or ""
// in a container. A shell session of a host repo runs it.
var hostShell string

// SetHostEnv prepares the environment of a guest on the host (ADR-014):
// RunDirEnv for creds and request, SHELL, and a PATH with the directory
// runDir/bin first, then the PATH of the login shell of the user. A
// systemd unit or a launchd job gets a short PATH, without ~/.local/bin
// and the other directories of the profile, so claude, codex and the
// language servers would not be found.
func SetHostEnv(runDir string) {
	_ = os.Setenv(RunDirEnv, runDir)
	hostShell = loginShell()
	_ = os.Setenv("SHELL", hostShell)
	path := os.Getenv("PATH")
	if p := loginPath(hostShell); p != "" {
		path = p
	}
	home, _ := os.UserHomeDir()
	path = withDirs(path, commonDirs(home))
	_ = os.Setenv("PATH", filepath.Join(runDir, "bin")+string(os.PathListSeparator)+path)
}

// loginShell returns the login shell of the user: SHELL, else the entry of
// the user database. launchd gives a job no SHELL.
func loginShell() string {
	if s := os.Getenv("SHELL"); filepath.IsAbs(s) {
		return s
	}
	if u, err := user.Current(); err == nil {
		if runtime.GOOS == "darwin" {
			out, err := exec.Command("/usr/bin/dscl", ".", "-read", "/Users/"+u.Username, "UserShell").Output()
			if s := dsclShell(string(out)); err == nil && s != "" {
				return s
			}
		} else if s := passwdShell("/etc/passwd", u.Username); s != "" {
			return s
		}
	}
	if runtime.GOOS == "darwin" {
		return "/bin/zsh"
	}
	return "/bin/bash"
}

// dsclShell reads the shell from the output of "dscl . -read ... UserShell".
func dsclShell(out string) string {
	v, ok := strings.CutPrefix(strings.TrimSpace(out), "UserShell:")
	if v = strings.TrimSpace(v); ok && filepath.IsAbs(v) {
		return v
	}
	return ""
}

// passwdShell reads the shell of name from a passwd file.
func passwdShell(path, name string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), ":")
		if len(fields) == 7 && fields[0] == name && filepath.IsAbs(fields[6]) {
			return fields[6]
		}
	}
	return ""
}

// The markers around the PATH in the output of the shell. A profile can
// print text before and after it.
const (
	pathStart = "__JAD_PATH_START__"
	pathEnd   = "__JAD_PATH_END__"
)

// loginPath returns the PATH of an interactive login shell, or of a
// login shell if the interactive one fails, or "". An interactive zsh
// also reads ~/.zshrc, where the installers of many tools, such as Claude
// Code, add their directory.
func loginPath(shell string) string {
	for _, flags := range []string{"-ilc", "-lc"} {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		cmd := exec.CommandContext(ctx, shell, flags, `printf '`+pathStart+`%s`+pathEnd+`' "$PATH"`)
		// No terminal: an interactive shell must not wait for input.
		cmd.Stdin = nil
		out, _ := cmd.Output()
		cancel()
		if p := parsePath(string(out)); p != "" {
			return p
		}
	}
	return ""
}

// parsePath returns the PATH between the markers, or "".
func parsePath(out string) string {
	_, rest, ok := strings.Cut(out, pathStart)
	if !ok {
		return ""
	}
	p, _, ok := strings.Cut(rest, pathEnd)
	if !ok || !strings.Contains(p, "/") || strings.ContainsAny(p, "\n\t") {
		return ""
	}
	return p
}

// commonDirs are the directories where the installers of agents put their
// command. They count only if they exist.
func commonDirs(home string) []string {
	dirs := []string{filepath.Join(home, ".local", "bin"), "/usr/local/bin"}
	if runtime.GOOS == "darwin" {
		dirs = append(dirs, "/opt/homebrew/bin")
	}
	return dirs
}

// withDirs appends each existing directory of dirs that path does not
// have yet.
func withDirs(path string, dirs []string) string {
	have := filepath.SplitList(path)
	for _, d := range dirs {
		if slices.Contains(have, d) {
			continue
		}
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			have = append(have, d)
		}
	}
	return strings.Join(slices.DeleteFunc(have, func(s string) bool { return s == "" }), string(os.PathListSeparator))
}

// shellArgv returns the command of a shell session: the login shell of the
// user on the host, and argv in a container.
func shellArgv(argv []string) []string {
	if hostShell != "" && slices.Equal(argv, []string{"bash", "-l"}) {
		return []string{hostShell, "-l"}
	}
	return argv
}
