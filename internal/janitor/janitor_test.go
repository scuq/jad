package janitor

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/scuq/jad/internal/podman"
)

func write(t *testing.T, path string, size int, age time.Duration) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	if age > 0 {
		at := time.Now().Add(-age)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
}

type fixture struct {
	deps  Deps
	fake  *podman.Fake
	vol   string // the home volume of repo "aaa"
	gone  string // the home volume of the removed repo "zzz"
	state string
	guest string
	repo  string
}

func setup(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()
	f := fixture{fake: podman.NewFake()}
	f.vol = filepath.Join(root, "vol", "jad-home-aaa")
	f.gone = filepath.Join(root, "vol", "jad-home-zzz")
	f.state = filepath.Join(root, "state", "repos")
	f.guest = filepath.Join(root, "state", "guest")
	f.repo = filepath.Join(root, "src", "app")
	day := 24 * time.Hour

	write(t, filepath.Join(f.vol, ".cache/go-build/ab/x"), 100, 0)
	write(t, filepath.Join(f.vol, ".cache/go/pkg/mod/m@v1/a.go"), 50, 0)
	// The module cache of Go has read-only directories.
	ro := filepath.Join(f.vol, ".cache/go/pkg/mod/m@v1")
	if err := os.Chmod(ro, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(ro, 0o755) })
	write(t, filepath.Join(f.vol, ".claude/projects/-work/old.jsonl"), 30, 40*day)
	write(t, filepath.Join(f.vol, ".claude/projects/-work/new.jsonl"), 7, 0)
	write(t, filepath.Join(f.vol, ".claude/todos/old.json"), 5, 40*day)
	write(t, filepath.Join(f.gone, "f"), 10, 0)
	write(t, filepath.Join(f.state, "aaa/scratch/x"), 1, 0)
	write(t, filepath.Join(f.state, "zzz/scratch/x"), 20, 0)
	write(t, filepath.Join(f.guest, "jad-guest-cur"), 3, 0)
	write(t, filepath.Join(f.guest, "jad-guest-old"), 4, 0)
	write(t, filepath.Join(f.repo, "Cargo.toml"), 1, 0)
	write(t, filepath.Join(f.repo, "target/debug/app"), 60, 0)

	f.fake.VolumeList = []podman.Volume{
		{Name: "jad-home-aaa", Mountpoint: f.vol},
		{Name: "jad-home-zzz", Mountpoint: f.gone},
	}
	f.fake.ImageList = []podman.Image{
		{ID: "sha256:1111111111111111", Size: 500, Dangling: true, Labels: map[string]string{podman.LabelRecipe: "r"}},
		{ID: "sha256:2222222222222222", Size: 700, Dangling: true},
		{ID: "sha256:3333333333333333", Size: 900, Names: []string{"localhost/aditor:latest"}},
		{ID: "sha256:4444444444444444", Size: 900, Names: []string{"localhost/jad:latest"}, Containers: 1},
	}
	f.fake.Containers["jad-gone-zzz"] = &podman.Info{Name: "jad-gone-zzz", State: "exited",
		Labels: map[string]string{podman.LabelManaged: "true", podman.LabelRepo: "zzz"}}
	f.deps = Deps{
		Store: f.fake, StateDir: f.state, GuestDir: f.guest,
		GuestInUse: map[string]bool{filepath.Join(f.guest, "jad-guest-cur"): true},
		// "outer" holds "app", as a host repo of the source directory.
		Repos:      []Repo{{ID: "outer", Name: "src", Path: filepath.Dir(f.repo), Host: true}, {ID: "aaa", Name: "app", Path: f.repo}},
		HomeVolume: func(id string) string { return "jad-home-" + id },
	}
	return f
}

func byKind(items []Item) map[string][]Item {
	m := map[string][]Item{}
	for _, it := range items {
		m[it.Kind] = append(m[it.Kind], it)
	}
	return m
}

func TestScan(t *testing.T) {
	f := setup(t)
	items, err := Scan(context.Background(), f.deps)
	if err != nil {
		t.Fatal(err)
	}
	k := byKind(items)
	want := map[string]int{
		KindImageDangling: 2, KindImageLegacy: 1, KindContainerOrphan: 1, KindVolumeOrphan: 1,
		KindStateOrphan: 1, KindGuestOld: 1, KindCache: 2, KindClaude: 2, KindBuild: 1,
	}
	for kind, n := range want {
		if len(k[kind]) != n {
			t.Errorf("%s: got %d items, want %d: %+v", kind, len(k[kind]), n, k[kind])
		}
	}
	for _, it := range k[KindImageDangling] {
		if want := it.Target == "sha256:1111111111111111"; it.Safe != want {
			t.Errorf("dangling %s: safe %v, want %v", it.Target, it.Safe, want)
		}
	}
	if k[KindBuild][0].Repo != "aaa" {
		t.Errorf("the build output belongs to %s, not to the inner repo", k[KindBuild][0].Repo)
	}
	if k[KindVolumeOrphan][0].Safe || k[KindBuild][0].Safe {
		t.Error("a volume or a build output is safe")
	}
	for _, it := range k[KindClaude] {
		if it.Label == "" || it.Bytes != 30 && it.Bytes != 5 {
			t.Errorf("claude item %+v: only the old files count", it)
		}
	}
	if k[KindStateOrphan][0].Repo != "zzz" || k[KindGuestOld][0].Label != "jad-guest-old" {
		t.Errorf("state or guest: %+v %+v", k[KindStateOrphan], k[KindGuestOld])
	}
	// The image that a container uses is not an item at all.
	for _, it := range items {
		if it.Target == "sha256:4444444444444444" {
			t.Errorf("an image with a name is an item: %+v", it)
		}
	}
	// The ID is stable.
	again, _ := Scan(context.Background(), f.deps)
	if again[0].ID != items[0].ID || len(items[0].ID) != 10 {
		t.Errorf("IDs differ: %s %s", again[0].ID, items[0].ID)
	}
}

func TestCleanSafe(t *testing.T) {
	f := setup(t)
	res, err := Clean(context.Background(), f.deps, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		if r.Error != "" {
			t.Errorf("%s %s: %s", r.Kind, r.Label, r.Error)
		}
	}
	if _, err := os.Stat(filepath.Join(f.vol, ".cache/go/pkg/mod")); !os.IsNotExist(err) {
		t.Errorf("module cache stays: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.vol, ".claude/projects/-work/new.jsonl")); err != nil {
		t.Errorf("a new transcript is gone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.vol, ".claude/projects/-work/old.jsonl")); !os.IsNotExist(err) {
		t.Errorf("an old transcript stays: %v", err)
	}
	for _, keep := range []string{f.gone, filepath.Join(f.repo, "target"), filepath.Join(f.state, "aaa"), filepath.Join(f.guest, "jad-guest-cur")} {
		if _, err := os.Stat(keep); err != nil {
			t.Errorf("%s is gone: %v", keep, err)
		}
	}
	if _, err := os.Stat(filepath.Join(f.state, "zzz")); !os.IsNotExist(err) {
		t.Error("orphan state stays")
	}
	if len(f.fake.ImageList) != 2 {
		t.Errorf("images: %+v", f.fake.ImageList)
	}
	if _, ok := f.fake.Containers["jad-gone-zzz"]; ok {
		t.Error("orphan container stays")
	}
}

func TestCleanSkipsRunning(t *testing.T) {
	f := setup(t)
	f.deps.Repos[1].Running = true
	items, _ := Scan(context.Background(), f.deps)
	var ids []string
	for _, it := range items {
		if it.Kind == KindCache || it.Kind == KindBuild {
			if it.Skip == "" {
				t.Errorf("%s in a running repo has no skip", it.Label)
			}
			ids = append(ids, it.ID)
		}
	}
	res, err := Clean(context.Background(), f.deps, ids, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		if r.Error == "" {
			t.Errorf("%s went in a running repo", r.Label)
		}
	}
	if _, err := os.Stat(filepath.Join(f.vol, ".cache/go-build/ab/x")); err != nil {
		t.Error("cache of a running repo is gone")
	}
}

func TestCleanByID(t *testing.T) {
	f := setup(t)
	items, _ := Scan(context.Background(), f.deps)
	var id string
	for _, it := range items {
		if it.Kind == KindBuild {
			id = it.ID
		}
	}
	if _, err := Clean(context.Background(), f.deps, []string{id}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.repo, "target")); !os.IsNotExist(err) {
		t.Error("build output stays")
	}
	if _, err := os.Stat(filepath.Join(f.vol, ".cache/go-build")); err != nil {
		t.Error("a clean by ID removed a different item")
	}
	if _, err := Clean(context.Background(), f.deps, []string{"nope"}, false); err == nil {
		t.Error("unknown ID: no error")
	}
	if _, err := Clean(context.Background(), f.deps, nil, false); err == nil {
		t.Error("no IDs and no safe: no error")
	}
}

func TestHostRepoReportOnly(t *testing.T) {
	f := setup(t)
	home := t.TempDir()
	f.deps.Home = home
	f.deps.Repos = append(f.deps.Repos, Repo{ID: "hhh", Name: "host", Path: "/home/u/src/x.y", Host: true})
	write(t, filepath.Join(home, ".claude/projects/-home-u-src-x-y/old.jsonl"), 9, 40*24*time.Hour)
	items, _ := Scan(context.Background(), f.deps)
	found := false
	for _, it := range items {
		if it.Repo == "hhh" {
			found = true
			if it.Safe || it.Skip == "" {
				t.Errorf("host item can go: %+v", it)
			}
		}
	}
	if !found {
		t.Fatal("no item of the host repo")
	}
	_, _ = Clean(context.Background(), f.deps, nil, true)
	if _, err := os.Stat(filepath.Join(home, ".claude/projects/-home-u-src-x-y/old.jsonl")); err != nil {
		t.Error("data of the host repo is gone")
	}
}

func TestClassify(t *testing.T) {
	list := []Process{
		{Pid: 10, Exe: "/usr/bin/jad"}, {Pid: 20, Exe: "/usr/local/bin/jad-guest"},
		{Pid: 21, Exe: "/usr/local/bin/jad-guest"}, {Pid: 30, Exe: "/usr/bin/jad"},
		{Pid: 40, Exe: "/old/jad (deleted)"}, {Pid: 50, Exe: "/x/jad-guest-abc"},
	}
	parent := map[int]int{21: 20, 20: 5, 30: 7, 40: 1, 50: 1}
	first := map[int]string{30: "janitor", 40: "daemon"}
	got := classify(list, map[int]string{20: "aaa"}, 10, parent, first)
	want := []string{RoleDaemon, RoleGuest, RolePart, RoleClient, RoleUnknown, RoleUnknown}
	for i, p := range got {
		if p.Role != want[i] {
			t.Errorf("pid %d: role %s, want %s", p.Pid, p.Role, want[i])
		}
	}
	if got[2].Repo != "aaa" {
		t.Errorf("part has repo %q", got[2].Repo)
	}
}
