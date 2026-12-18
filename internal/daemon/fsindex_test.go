package daemon

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDirIndex(t *testing.T) {
	e := newEnv(t, os.Getpid())
	home := e.p.Home
	for _, dir := range []string{
		"src/tool/.git", "src/tool/node_modules/pkg", "src/.hidden/deep",
		"rust/target/debug", "notrust/target", "go/pkg/mod", "a/b/c/d/e/f/g",
	} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(home, "rust", "Cargo.toml"), nil, 0o644)
	outside := filepath.Join(filepath.Dir(home), "outside")
	_ = os.MkdirAll(outside, 0o755)
	_ = os.Symlink(outside, filepath.Join(home, "out-link"))
	if _, _, err := e.d.AddRepo(e.repo); err != nil {
		t.Fatal(err)
	}

	idx, err := e.d.DirIndex(false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]IndexEntry{}
	for _, d := range idx.Dirs {
		got[d.Rel] = d
	}
	for _, want := range []string{"src", "src/tool", "rust", "notrust/target", "go", "a/b/c/d/e/f"} {
		if _, ok := got[want]; !ok {
			t.Errorf("%s is not in the index", want)
		}
	}
	for _, no := range []string{
		"src/tool/node_modules", "src/.hidden", "src/tool/.git", "rust/target",
		"go/pkg", "out-link", "a/b/c/d/e/f/g",
	} {
		if _, ok := got[no]; ok {
			t.Errorf("%s is in the index", no)
		}
	}
	rel, _ := filepath.Rel(home, e.repo)
	if !got["src/tool"].Git || got[filepath.ToSlash(rel)].Repo == "" {
		t.Errorf("flags: %+v %+v", got["src/tool"], got[filepath.ToSlash(rel)])
	}
	if idx.Dirs[0].Rel == "a/b/c/d/e/f" {
		t.Error("the index is not breadth first")
	}

	idx, _ = e.d.DirIndex(true)
	found := false
	for _, d := range idx.Dirs {
		found = found || d.Rel == "src/.hidden/deep"
	}
	if !found {
		t.Error("hidden directories are not in the index with hidden set")
	}

	rec := httptest.NewRecorder()
	e.d.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/v1/fs/index?hidden=1", nil))
	var out DirIndex
	if rec.Code != http.StatusOK || json.NewDecoder(rec.Body).Decode(&out) != nil || out.Home != home || len(out.Dirs) == 0 {
		t.Fatalf("API: %d %+v", rec.Code, out)
	}
}
