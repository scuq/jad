package guest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/scuq/aditor/internal/proto"
)

func workServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	return New(Config{WorkDir: dir}), dir
}

func TestRelPath(t *testing.T) {
	for p, want := range map[string]string{"": ".", "a/b": "a/b", "a/./b/": "a/b", "a/../b": "b"} {
		if got, err := relPath(p); err != nil || got != want {
			t.Errorf("relPath(%q) = %q, %v", p, got, err)
		}
	}
	for _, p := range []string{"/etc/passwd", "..", "../x", "a/../../x", "a\x00b", `a\..\b`} {
		if _, err := relPath(p); err == nil {
			t.Errorf("relPath(%q) accepted", p)
		}
	}
}

func TestReadListAndRefusals(t *testing.T) {
	s, dir := workServer(t)
	_ = os.MkdirAll(filepath.Join(dir, "src"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "src", "a.go"), []byte("package a\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "bin"), []byte{0xff, 0xfe, 0}, 0o644)
	_ = os.WriteFile(filepath.Join(dir, "big"), make([]byte, proto.MaxFile+1), 0o644)
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret"), []byte("x"), 0o644)
	_ = os.Symlink(outside, filepath.Join(dir, "out"))
	_ = os.Symlink("src", filepath.Join(dir, "inside"))

	f, err := s.fsRead("src/a.go")
	if err != nil || f.Content != "package a\n" || f.Hash != hashOf([]byte("package a\n")) {
		t.Fatalf("fsRead = %+v, %v", f, err)
	}
	if f, err := s.fsRead("inside/a.go"); err != nil || f.Size != 10 {
		t.Fatalf("read through a link inside: %+v, %v", f, err)
	}
	for _, p := range []string{"out/secret", "../" + filepath.Base(outside) + "/secret", "bin", "big", "src", "missing"} {
		if _, err := s.fsRead(p); err == nil {
			t.Errorf("fsRead(%q) accepted", p)
		}
	}
	if _, data, err := s.readFile("bin"); err != nil || len(data) != 3 {
		t.Errorf("readFile(bin) = %v, %v", data, err)
	}
	for _, p := range []string{"out/secret", "big", "src"} {
		if _, _, err := s.readFile(p); err == nil {
			t.Errorf("readFile(%q) accepted", p)
		}
	}
	if _, err := s.fsList("out"); err == nil {
		t.Error("fsList followed a link out of the work directory")
	}
	l, err := s.fsList("")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range l.Entries {
		names = append(names, e.Name)
		if e.Name == "out" && (e.Dir || !e.Symlink) {
			t.Errorf("a link out of the work directory is a directory: %+v", e)
		}
		if e.Name == "inside" && !e.Dir {
			t.Errorf("a link to a directory inside is no directory: %+v", e)
		}
	}
	if got := strings.Join(names, ","); got != "inside,src,big,bin,out" {
		t.Errorf("entries = %s", got)
	}
}

func TestWrite(t *testing.T) {
	s, dir := workServer(t)
	_ = os.WriteFile(filepath.Join(dir, "run.sh"), []byte("echo 1\n"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, ".git"), 0o755)

	w, err := s.fsWrite(proto.FsWrite{Path: "new.txt", Content: "hello\n"})
	if err != nil || w.Conflict || w.Hash != hashOf([]byte("hello\n")) {
		t.Fatalf("new file: %+v, %v", w, err)
	}
	if w, _ := s.fsWrite(proto.FsWrite{Path: "new.txt", Content: "again\n"}); !w.Conflict {
		t.Fatal("a write with no base hash replaced a file")
	}

	old := hashOf([]byte("echo 1\n"))
	// An agent changes the file after the read of the editor.
	_ = os.WriteFile(filepath.Join(dir, "run.sh"), []byte("echo 2\n"), 0o755)
	w, err = s.fsWrite(proto.FsWrite{Path: "run.sh", Content: "echo 3\n", BaseHash: old})
	if err != nil || !w.Conflict || w.Current != hashOf([]byte("echo 2\n")) {
		t.Fatalf("stale write = %+v, %v", w, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "run.sh")); string(b) != "echo 2\n" {
		t.Fatalf("a conflict changed the file: %q", b)
	}
	w, err = s.fsWrite(proto.FsWrite{Path: "run.sh", Content: "echo 3\n", BaseHash: w.Current})
	if err != nil || w.Conflict {
		t.Fatalf("write = %+v, %v", w, err)
	}
	if st, _ := os.Stat(filepath.Join(dir, "run.sh")); st.Mode().Perm() != 0o755 {
		t.Errorf("mode = %o, want 755", st.Mode().Perm())
	}

	if w, _ := s.fsWrite(proto.FsWrite{Path: "gone.txt", Content: "x", BaseHash: old}); !w.Conflict {
		t.Error("a write to a removed file is no conflict")
	}
	for _, p := range []string{".git/config", ".git", "../x", "/tmp/x", "missing/dir/x"} {
		if _, err := s.fsWrite(proto.FsWrite{Path: p, Content: "x"}); err == nil {
			t.Errorf("fsWrite(%q) accepted", p)
		}
	}
	if _, err := s.fsWrite(proto.FsWrite{Path: "large", Content: strings.Repeat("x", proto.MaxFile+1)}); err == nil {
		t.Error("fsWrite accepted a large text")
	}
	des, _ := os.ReadDir(dir)
	for _, de := range des {
		if strings.Contains(de.Name(), ".aditor-") {
			t.Errorf("temporary file left: %s", de.Name())
		}
	}
}

func TestWatchTree(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
	got := make(chan proto.FsChange, 10)
	stop := make(chan struct{})
	defer close(stop)
	go func() { _ = watchTree(dir, func(c proto.FsChange) { got <- c }, stop) }()
	time.Sleep(100 * time.Millisecond)

	_ = os.WriteFile(filepath.Join(dir, ".git", "index"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x"), 0o644)
	_ = os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	time.Sleep(50 * time.Millisecond)
	_ = os.WriteFile(filepath.Join(dir, "sub", "b.txt"), []byte("x"), 0o644)

	seen := map[string]bool{}
	deadline := time.After(3 * time.Second)
	for !seen["a.txt"] || !seen["sub/b.txt"] {
		select {
		case c := <-got:
			for _, p := range c.Paths {
				seen[p] = true
			}
		case <-deadline:
			t.Fatalf("paths seen: %v", seen)
		}
	}
	if seen[".git/index"] {
		t.Error("the watch reported a change in .git")
	}
}
