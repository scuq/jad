package daemon

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/scuq/aditor/internal/registry"
)

func TestListDir(t *testing.T) {
	e := newEnv(t, os.Getpid())
	home := e.p.Home
	outside := filepath.Join(filepath.Dir(home), "outside")
	for _, dir := range []string{"src/tool/.git", ".config", outside} {
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(home, dir)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(home, "file.txt"), nil, 0o644)
	_ = os.Symlink(outside, filepath.Join(home, "out-link"))
	_ = os.Symlink(filepath.Join(home, "src"), filepath.Join(home, "src-link"))
	if _, _, err := e.d.AddRepo(e.repo); err != nil {
		t.Fatal(err)
	}

	l, err := e.d.ListDir("")
	if err != nil {
		t.Fatal(err)
	}
	if l.Path != home || l.Parent != "" {
		t.Fatalf("home listing %+v", l)
	}
	got := map[string]DirEntry{}
	for _, d := range l.Dirs {
		got[d.Name] = d
	}
	if _, ok := got["file.txt"]; ok {
		t.Error("a file is in the listing")
	}
	if _, ok := got["out-link"]; ok {
		t.Error("a symlink out of home is in the listing")
	}
	if d := got["src-link"]; d.Path != filepath.Join(home, "src") {
		t.Errorf("symlink inside home: %+v", d)
	}
	if !got[".config"].Hidden || got["proj"].Repo == "" || !got["proj"].Git {
		t.Errorf("flags: %+v", got)
	}

	l, err = e.d.ListDir(filepath.Join(home, "src"))
	if err != nil || len(l.Dirs) != 1 || !l.Dirs[0].Git || l.Parent != home {
		t.Fatalf("src listing %+v %v", l, err)
	}
	for _, bad := range []string{
		outside, filepath.Dir(home), "relative/path",
		home + "/src/../src", filepath.Join(home, "out-link"),
		filepath.Join(home, "missing"),
	} {
		if _, err := e.d.ListDir(bad); !errors.Is(err, registry.ErrBadPath) {
			t.Errorf("ListDir(%q) = %v", bad, err)
		}
	}

	// The API answers 400 for a refused path.
	rec := httptest.NewRecorder()
	e.d.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/v1/fs?path="+url.QueryEscape(outside), nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("API outside home: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	e.d.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/v1/fs", nil))
	var out DirList
	if rec.Code != http.StatusOK || json.NewDecoder(rec.Body).Decode(&out) != nil || out.Home != home {
		t.Fatalf("API home: %d %+v", rec.Code, out)
	}
}
