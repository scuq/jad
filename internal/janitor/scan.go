package janitor

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/scuq/jad/internal/podman"
)

// legacyName is the name of jad before ADR-012.
const legacyName = "aditor"

// cachePaths are the tool caches in a home volume, relative to the home
// directory. The image sets XDG_CACHE_HOME and GOPATH below ~/.cache.
var cachePaths = []struct{ rel, label string }{
	{".cache/go-build", "Go build cache"},
	{".cache/go/pkg/mod", "Go module cache"},
	{"go/pkg/mod", "Go module cache"},
	{".cargo/registry", "Cargo registry"},
	{".cargo/git", "Cargo git checkouts"},
	{".cache/npm", "npm cache"},
	{".npm/_cacache", "npm cache"},
	{".cache/pip", "pip cache"},
}

// claudePaths are the data of Claude Code in a home directory. A clean
// removes only their entries that are older than the days of the scan.
var claudePaths = []struct {
	rel, label string
	nested     bool
}{
	{".claude/projects", "Claude transcripts", true},
	{".claude/shell-snapshots", "Claude shell snapshots", false},
	{".claude/todos", "Claude todo lists", false},
	{".claude/debug", "Claude debug logs", false},
	{".claude/file-history", "Claude file history", false},
}

// ContainerInfo is one container of jad or of aditor.
type ContainerInfo struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Image    string `json:"image,omitempty"`
	Repo     string `json:"repo,omitempty"`
	RepoName string `json:"repo_name,omitempty"`
	Known    bool   `json:"known"`  // the repo is in the registry
	Legacy   bool   `json:"legacy"` // a container of aditor
	GuestOld bool   `json:"guest_old,omitempty"`
}

// Containers returns the containers of jad and of aditor.
func Containers(ctx context.Context, d Deps, guestHash string) ([]ContainerInfo, error) {
	if d.Store == nil {
		return []ContainerInfo{}, nil
	}
	all, err := d.Store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	repos := repoMap(d.Repos)
	out := []ContainerInfo{}
	for _, e := range all {
		legacy := e.Labels["io."+legacyName+".managed"] == "true" || strings.HasPrefix(e.Name, legacyName+"-")
		if e.Labels[podman.LabelManaged] != "true" && !legacy {
			continue
		}
		c := ContainerInfo{Name: e.Name, State: e.State, Image: e.Image, Legacy: legacy}
		c.Repo = e.Labels[podman.LabelRepo]
		if legacy {
			c.Repo = e.Labels["io."+legacyName+".repo"]
		}
		if r, ok := repos[c.Repo]; ok {
			c.Known, c.RepoName = !legacy, r.Name
		}
		if !legacy && guestHash != "" {
			c.GuestOld = e.Labels[podman.LabelGuest] != guestHash
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b ContainerInfo) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// Scan finds the items. It counts the bytes of each tree until ctx ends;
// an item that it did not count to the end is Partial.
func Scan(ctx context.Context, d Deps) ([]Item, error) {
	if d.Now.IsZero() {
		d.Now = time.Now()
	}
	cutoff := d.Now.AddDate(0, 0, -d.days())
	s := &scanner{ctx: ctx, d: d, repos: repoMap(d.Repos), cutoff: cutoff}
	var vols []podman.Volume
	var entries []podman.Entry
	if d.Store != nil {
		var err error
		if entries, err = d.Store.ListAll(ctx); err != nil {
			return nil, err
		}
		if vols, err = d.Store.ListVolumes(ctx); err != nil {
			return nil, err
		}
		if err := s.images(); err != nil {
			return nil, err
		}
		s.containers(entries)
		s.volumes(vols, entries)
	}
	s.state()
	s.guests(entries)
	s.hostClaude()
	s.builds()
	for i := range s.items {
		s.items[i].ID = itemID(s.items[i].Kind, s.items[i].Target)
	}
	slices.SortStableFunc(s.items, func(a, b Item) int {
		if c := strings.Compare(a.Kind, b.Kind); c != 0 {
			return c
		}
		return strings.Compare(a.Label, b.Label)
	})
	return s.items, nil
}

type scanner struct {
	ctx    context.Context
	d      Deps
	repos  map[string]Repo
	cutoff time.Time
	items  []Item
}

func repoMap(list []Repo) map[string]Repo {
	m := map[string]Repo{}
	for _, r := range list {
		m[r.ID] = r
	}
	return m
}

func (s *scanner) add(it Item) {
	if r, ok := s.repos[it.Repo]; ok {
		it.RepoName = r.Name
	}
	s.items = append(s.items, it)
}

func shortID(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func (s *scanner) images() error {
	list, err := s.d.Store.ListImages(s.ctx)
	if err != nil {
		return err
	}
	for _, im := range list {
		old := ""
		for _, n := range im.Names {
			if strings.HasPrefix(n, "localhost/"+legacyName) {
				old = n
			}
		}
		it := Item{Target: im.ID, Bytes: im.Size, Modified: im.Created}
		switch {
		case old != "":
			it.Kind, it.Label, it.Safe = KindImageLegacy, old, true
			it.Note = "an image of aditor, the name of jad before 0.2"
		case im.Dangling || len(im.Names) == 0:
			ours := im.Labels[podman.LabelRecipe] != "" || im.Labels["io."+legacyName+".recipe"] != ""
			it.Kind, it.Label, it.Safe = KindImageDangling, "<none> "+shortID(im.ID), ours
			if ours {
				it.Note = "an old build of the jad image"
			} else {
				it.Note = "an image without a name, not from jad"
			}
		default:
			continue
		}
		if im.Containers > 0 {
			it.Skip = fmt.Sprintf("%d container(s) use the image", im.Containers)
		}
		s.add(it)
	}
	return nil
}

func (s *scanner) containers(entries []podman.Entry) {
	for _, e := range entries {
		legacy := e.Labels["io."+legacyName+".managed"] == "true"
		if e.Labels[podman.LabelManaged] != "true" && !legacy {
			continue
		}
		if e.State == "running" || e.State == "paused" {
			continue
		}
		repo := e.Labels[podman.LabelRepo]
		if _, ok := s.repos[repo]; ok && !legacy {
			// The next start of the repo removes it.
			continue
		}
		s.add(Item{
			Kind: KindContainerOrphan, Target: e.Name, Label: e.Name, Repo: repo, Safe: true,
			Note: "a stopped container of a repo that jad no longer knows",
		})
	}
}

// used reports that a container that runs uses the volume of repo id.
func used(entries []podman.Entry, id string) bool {
	for _, e := range entries {
		r := e.Labels[podman.LabelRepo]
		if r == "" {
			r = e.Labels["io."+legacyName+".repo"]
		}
		if r == id && e.State == "running" {
			return true
		}
	}
	return false
}

func (s *scanner) volumes(vols []podman.Volume, entries []podman.Entry) {
	for _, v := range vols {
		if id, ok := strings.CutPrefix(v.Name, "jad-home-"); ok {
			r, known := s.repos[id]
			if !known {
				it := Item{Kind: KindVolumeOrphan, Target: v.Name, Label: v.Name, Repo: id, Modified: v.Created,
					Note: "the home volume of a removed repo: its logins, settings, and history"}
				it.Bytes, it.Partial = dirSize(s.ctx, v.Mountpoint)
				if used(entries, id) {
					it.Skip = "a container that runs uses the volume"
				}
				s.add(it)
				continue
			}
			if !r.Host && v.Mountpoint != "" {
				s.home(r, v.Mountpoint)
			}
			continue
		}
		if id, ok := strings.CutPrefix(v.Name, legacyName+"-home-"); ok {
			it := Item{Kind: KindVolumeLegacy, Target: v.Name, Label: v.Name, Repo: id, Modified: v.Created,
				Note: "the home volume of aditor, the name of jad before 0.2"}
			it.Bytes, it.Partial = dirSize(s.ctx, v.Mountpoint)
			if _, known := s.repos[id]; known && s.d.LegacyCopied != nil && !s.d.LegacyCopied(id) {
				it.Skip = "the copy to the jad home volume has not ended"
			} else if used(entries, id) && !known {
				it.Skip = "a container that runs uses the volume"
			}
			s.add(it)
		}
	}
}

// home adds the caches and the old Claude data in the home volume of r.
func (s *scanner) home(r Repo, root string) {
	skip := ""
	if r.Running {
		skip = "the container runs: stop the repo first"
	}
	for _, c := range cachePaths {
		p := filepath.Join(root, c.rel)
		if !isDir(p) {
			continue
		}
		it := Item{Kind: KindCache, Repo: r.ID, Target: p, Label: c.label + " (~/" + c.rel + ")", Safe: true, Skip: skip}
		it.Bytes, it.Partial = dirSize(s.ctx, p)
		if it.Bytes > 0 {
			s.add(it)
		}
	}
	for _, c := range claudePaths {
		s.claude(r, filepath.Join(root, c.rel), c.label+" (~/"+c.rel+")", c.nested, true, skip)
	}
}

// claude adds the entries of dir that are older than the cutoff, as one
// item.
func (s *scanner) claude(r Repo, dir, label string, nested, safe bool, skip string) {
	if !isDir(dir) {
		return
	}
	old := oldEntries(dir, s.cutoff, nested)
	if len(old) == 0 {
		return
	}
	it := Item{
		Kind: KindClaude, Repo: r.ID, Target: dir, Safe: safe, Skip: skip, cutoff: s.cutoff, nested: nested,
		Label: fmt.Sprintf("%s, %d older than %d days", label, len(old), s.d.days()),
	}
	for _, p := range old {
		n, partial := dirSize(s.ctx, p)
		it.Bytes += n
		it.Partial = it.Partial || partial
	}
	s.add(it)
}

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// hostClaude reports the old Claude data of each host repo. The data is
// the own data of the user: the janitor never removes it (ADR-017).
func (s *scanner) hostClaude() {
	if s.d.Home == "" {
		return
	}
	for _, r := range s.d.Repos {
		if !r.Host {
			continue
		}
		dir := filepath.Join(s.d.Home, ".claude", "projects", nonAlnum.ReplaceAllString(r.Path, "-"))
		s.claude(r, dir, "Claude transcripts of the host repo", false, false,
			"a host repo: remove your own data in ~/.claude by hand")
	}
}

func (s *scanner) state() {
	if s.d.StateDir == "" {
		return
	}
	es, err := os.ReadDir(s.d.StateDir)
	if err != nil {
		return
	}
	for _, e := range es {
		if !e.IsDir() {
			continue
		}
		if _, ok := s.repos[e.Name()]; ok {
			continue
		}
		p := filepath.Join(s.d.StateDir, e.Name())
		it := Item{Kind: KindStateOrphan, Target: p, Label: "state of removed repo " + e.Name(), Repo: e.Name(), Safe: true,
			Note: "the scratch directory and the folder mounts of a removed repo"}
		it.Bytes, it.Partial = dirSize(s.ctx, p)
		if info, err := e.Info(); err == nil {
			it.Modified = info.ModTime()
		}
		s.add(it)
	}
}

func (s *scanner) guests(entries []podman.Entry) {
	if s.d.GuestDir == "" {
		return
	}
	hashes := map[string]bool{}
	for _, e := range entries {
		if h := e.Labels[podman.LabelGuest]; h != "" {
			hashes[h] = true
		}
	}
	es, err := os.ReadDir(s.d.GuestDir)
	if err != nil {
		return
	}
	for _, e := range es {
		h, ok := strings.CutPrefix(e.Name(), "jad-guest-")
		if !ok || e.IsDir() {
			continue
		}
		p := filepath.Join(s.d.GuestDir, e.Name())
		if s.d.GuestInUse[p] || hashes[h] {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		s.add(Item{Kind: KindGuestOld, Target: p, Label: e.Name(), Bytes: info.Size(), Modified: info.ModTime(), Safe: true,
			Note: "the guest binary of an older build that no container uses"})
	}
}

// builds reports build outputs in the directory of each repo, to a depth
// of 3 below it. A repo inside a different repo gives the same output
// once, for the inner repo.
func (s *scanner) builds() {
	repos := slices.Clone(s.d.Repos)
	slices.SortStableFunc(repos, func(a, b Repo) int { return len(b.Path) - len(a.Path) })
	seen := map[string]bool{}
	for _, r := range repos {
		if r.Path == "" {
			continue
		}
		skip := ""
		switch {
		case r.Host:
			skip = "a host repo: remove its build outputs by hand"
		case r.Running:
			skip = "the container runs: stop the repo first"
		}
		root := filepath.Clean(r.Path)
		_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			if s.ctx.Err() != nil {
				return filepath.SkipAll
			}
			if err != nil || !e.IsDir() {
				return nil
			}
			if p == root {
				return nil
			}
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			parent := filepath.Dir(p)
			label := ""
			switch {
			case name == "target" && (exists(filepath.Join(parent, "Cargo.toml")) || exists(filepath.Join(p, "CACHEDIR.TAG"))):
				label = "Rust build output"
			case name == "node_modules" && exists(filepath.Join(parent, "package.json")):
				label = "npm packages"
			}
			if label != "" {
				rel, _ := filepath.Rel(root, p)
				it := Item{Kind: KindBuild, Repo: r.ID, Target: p, Label: label + " (" + rel + ")", Skip: skip,
					Note: "the next build makes it again"}
				it.Bytes, it.Partial = dirSize(s.ctx, p)
				if within(root, p) && !seen[p] {
					seen[p] = true
					s.add(it)
				}
				return filepath.SkipDir
			}
			if strings.Count(strings.TrimPrefix(p, root), string(filepath.Separator)) >= 3 {
				return filepath.SkipDir
			}
			return nil
		})
	}
}

func isDir(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.IsDir()
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// dirSize returns the bytes of the regular files below path. It does not
// follow a symbolic link and skips what it cannot read. It returns partial
// if ctx ends before the count.
func dirSize(ctx context.Context, path string) (int64, bool) {
	if path == "" {
		return 0, false
	}
	var n int64
	partial := false
	_ = filepath.WalkDir(path, func(_ string, e fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			partial = true
			return filepath.SkipAll
		}
		if err != nil || !e.Type().IsRegular() {
			return nil
		}
		if info, ierr := e.Info(); ierr == nil {
			n += info.Size()
		}
		return nil
	})
	return n, partial
}
