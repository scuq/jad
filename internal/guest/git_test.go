package guest

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/scuq/aditor/internal/proto"
)

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestGitStatusAndHead(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	s, dir := workServer(t)
	if st, err := s.gitStatus(); err != nil || st.Repo {
		t.Fatalf("status outside a repo = %+v, %v", st, err)
	}
	run(t, dir, "init", "-q", "-b", "main")
	for name, text := range map[string]string{"a.txt": "one\n", "b.txt": "b\n", "c.txt": "c\n", "d.txt": "d\n"} {
		_ = os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
	}
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-q", "-m", "first")

	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("two\n"), 0o644)
	_ = os.Remove(filepath.Join(dir, "b.txt"))
	run(t, dir, "mv", "c.txt", "e f.txt")
	_ = os.WriteFile(filepath.Join(dir, "new.txt"), []byte("n\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "staged.txt"), []byte("s\n"), 0o644)
	run(t, dir, "add", "staged.txt")

	st, err := s.gitStatus()
	if err != nil || !st.Repo || st.Branch != "main" {
		t.Fatalf("status = %+v, %v", st, err)
	}
	got := map[string]proto.GitFile{}
	for _, f := range st.Files {
		got[f.Path] = f
	}
	want := map[string]string{"a.txt": "M", "b.txt": "D", "e f.txt": "R", "new.txt": "?", "staged.txt": "A"}
	if len(got) != len(want) {
		t.Fatalf("files = %+v", st.Files)
	}
	for p, c := range want {
		if got[p].Code != c {
			t.Errorf("%s: code %q, want %q", p, got[p].Code, c)
		}
	}
	if got["e f.txt"].Orig != "c.txt" || !got["staged.txt"].Staged || got["a.txt"].Staged {
		t.Errorf("rename or staged flags: %+v", st.Files)
	}

	h, err := s.gitHead("a.txt")
	if err != nil || h.Content != "one\n" || h.New {
		t.Fatalf("head a.txt = %+v, %v", h, err)
	}
	if h, err := s.gitHead("new.txt"); err != nil || !h.New {
		t.Fatalf("head new.txt = %+v, %v", h, err)
	}
	if _, err := s.gitHead("../x"); err == nil {
		t.Fatal("gitHead accepted ../x")
	}
}
