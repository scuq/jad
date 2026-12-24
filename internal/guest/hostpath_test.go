package guest

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParsePath(t *testing.T) {
	cases := map[string]string{
		"motd\n" + pathStart + "/a:/b" + pathEnd + "bye": "/a:/b",
		pathStart + "/a:/b":          "",
		"no markers":                 "",
		pathStart + "a\nb" + pathEnd: "",
	}
	for in, want := range cases {
		if got := parsePath(in); got != want {
			t.Errorf("parsePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWithDirs(t *testing.T) {
	d := t.TempDir()
	got := withDirs("/usr/bin:"+d, []string{d, filepath.Join(d, "missing"), "/"})
	if got != "/usr/bin:"+d+":/" {
		t.Errorf("withDirs = %q", got)
	}
}

func TestShells(t *testing.T) {
	if got := dsclShell("UserShell: /bin/zsh\n"); got != "/bin/zsh" {
		t.Errorf("dsclShell = %q", got)
	}
	if got := dsclShell("No such key"); got != "" {
		t.Errorf("dsclShell of an error = %q", got)
	}
	pw := filepath.Join(t.TempDir(), "passwd")
	_ = os.WriteFile(pw, []byte("root:x:0:0::/root:/bin/sh\nalice:x:1000:1000::/home/alice:/usr/bin/fish\n"), 0o644)
	if got := passwdShell(pw, "alice"); got != "/usr/bin/fish" {
		t.Errorf("passwdShell = %q", got)
	}
}

func TestShellArgv(t *testing.T) {
	old := hostShell
	t.Cleanup(func() { hostShell = old })
	hostShell = ""
	if got := shellArgv([]string{"bash", "-l"}); !slices.Equal(got, []string{"bash", "-l"}) {
		t.Errorf("container: %v", got)
	}
	hostShell = "/bin/zsh"
	if got := shellArgv([]string{"bash", "-l"}); !slices.Equal(got, []string{"/bin/zsh", "-l"}) {
		t.Errorf("host: %v", got)
	}
}

func TestLoginPathOfAShell(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	t.Setenv("PATH", "/usr/bin:/bin")
	// sh -i without a terminal can fail; sh -l gives the PATH.
	if p := loginPath("/bin/sh"); p == "" {
		t.Error("no PATH from /bin/sh")
	}
}

func TestLoginEnvTakesTheAgentSocket(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("SSH_AUTH_SOCK", "/tmp/agent.sock")
	if p, sock := loginEnv("/bin/sh"); p == "" || sock != "/tmp/agent.sock" {
		t.Errorf("loginEnv = %q, %q", p, sock)
	}
	for in, want := range map[string]string{
		"x" + sockStart + "/Users/a/Library/Containers/s/Data/socket.ssh" + sockEnd: "/Users/a/Library/Containers/s/Data/socket.ssh",
		sockStart + sockEnd:              "",
		sockStart + "relative" + sockEnd: "",
		sockStart + "/a\nb" + sockEnd:    "",
		"no markers":                     "",
	} {
		if got := parseSock(in); got != want {
			t.Errorf("parseSock(%q) = %q, want %q", in, got, want)
		}
	}
}
