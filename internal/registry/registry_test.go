package registry

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func setup(t *testing.T) (home, file string, s *Store) {
	t.Helper()
	base := t.TempDir()
	home = filepath.Join(base, "home")
	if err := os.MkdirAll(filepath.Join(home, "proj"), 0o755); err != nil {
		t.Fatal(err)
	}
	file = filepath.Join(base, "state", "repos.json")
	s, err := Open(file, home)
	if err != nil {
		t.Fatal(err)
	}
	return home, file, s
}

func TestAddPersistsAndIsIdempotent(t *testing.T) {
	home, file, s := setup(t)
	r, created, err := s.Add(filepath.Join(home, "proj", "."))
	if err != nil || !created || r.Name != "proj" || r.GitMode != GitGuarded || len(r.ID) != IDLength {
		t.Fatalf("Add = %+v, %v, %v", r, created, err)
	}
	if _, created, _ := s.Add(filepath.Join(home, "proj")); created {
		t.Fatal("second Add created a new repo")
	}
	st, err := os.Stat(file)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("registry file: %v, %v", st, err)
	}
	s2, err := Open(file, home)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := s2.Get(r.ID); !ok || got.Path != r.Path {
		t.Fatalf("after reload: %+v, %v", got, ok)
	}
	if err := s2.Remove(r.ID); err != nil {
		t.Fatal(err)
	}
	if err := s2.Remove(r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second Remove: %v", err)
	}
}

func TestAddRefusesBadPaths(t *testing.T) {
	home, _, s := setup(t)
	file := filepath.Join(home, "file.txt")
	_ = os.WriteFile(file, nil, 0o600)
	outside := t.TempDir()
	link := filepath.Join(home, "link")
	_ = os.Symlink(outside, link)
	for _, p := range []string{home, file, outside, link, filepath.Join(home, "missing"), "/"} {
		if _, _, err := s.Add(p); !errors.Is(err, ErrBadPath) {
			t.Errorf("Add(%s) err = %v, want ErrBadPath", p, err)
		}
	}
}

func TestOpenRefusesOtherVersion(t *testing.T) {
	home, file, _ := setup(t)
	_ = os.MkdirAll(filepath.Dir(file), 0o700)
	_ = os.WriteFile(file, []byte(`{"version": 99, "repos": []}`), 0o600)
	if _, err := Open(file, home); err == nil {
		t.Fatal("Open accepted version 99")
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"my repo!":                      "my-repo",
		"..x..":                         "x",
		"a-very-long-name-of-a-project": "a-very-long-name-of-a-pr",
		"日本":                            "",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAddHost(t *testing.T) {
	home, file, s := setup(t)
	r, created, err := s.AddAs(filepath.Join(home, "proj"), true)
	if err != nil || !created || !r.Host {
		t.Fatalf("AddAs = %+v, %v, %v", r, created, err)
	}
	if _, _, err := s.Add(filepath.Join(home, "proj")); !errors.Is(err, ErrBadPath) {
		t.Fatalf("add as a container repo: %v", err)
	}
	s2, err := Open(file, home)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s2.Get(r.ID); !got.Host {
		t.Fatal("the host flag did not persist")
	}
}
