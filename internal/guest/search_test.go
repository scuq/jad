package guest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/scuq/aditor/internal/proto"
)

func TestFilesAndSearch(t *testing.T) {
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("no rg")
	}
	s, dir := workServer(t)
	_ = os.MkdirAll(filepath.Join(dir, "src"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("needle\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("build/\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "build"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "build", "out.txt"), []byte("needle\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "src", "a.go"), []byte("package a\n\n\tx := \"ü Needle\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "b.txt"), []byte("a.b needle\n"), 0o644)
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "c.txt"), []byte("needle\n"), 0o644)
	_ = os.Symlink(outside, filepath.Join(dir, "out"))

	f, err := s.fsFiles()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.Paths, ","); got != ".gitignore,b.txt,src/a.go" {
		t.Fatalf("files = %s", got)
	}

	m, err := s.fsSearch(proto.FsSearch{Query: "needle"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range m.Matches {
		got = append(got, x.Path+":"+strconv.Itoa(x.Line)+":"+strconv.Itoa(x.Col))
	}
	// Not .git, not the ignored build/, not the link out of the tree.
	// The column of src/a.go counts ü as one character.
	if strings.Join(got, ",") != "b.txt:1:5,src/a.go:3:10" && strings.Join(got, ",") != "src/a.go:3:10,b.txt:1:5" {
		t.Fatalf("matches = %v", got)
	}
	if m, _ := s.fsSearch(proto.FsSearch{Query: "needle", Case: true}); len(m.Matches) != 1 {
		t.Fatalf("case: %+v", m)
	}
	// A literal query: the dot matches only a dot.
	if m, _ := s.fsSearch(proto.FsSearch{Query: "a.b"}); len(m.Matches) != 1 {
		t.Fatalf("literal: %+v", m)
	}
	if m, _ := s.fsSearch(proto.FsSearch{Query: "^pack", Regex: true}); len(m.Matches) != 1 || m.Matches[0].Path != "src/a.go" {
		t.Fatalf("regex: %+v", m)
	}
	// A query that looks like an option stays a query.
	if _, err := s.fsSearch(proto.FsSearch{Query: "--files"}); err != nil {
		t.Fatalf("query like an option: %v", err)
	}
}
