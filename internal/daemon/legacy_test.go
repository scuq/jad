package daemon

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/scuq/jad/internal/podman"
)

func TestMigrateLegacy(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	e.rt.Containers["aditor-x-"+r.ID] = &podman.Info{
		Name: "aditor-x-" + r.ID, State: "running", Running: true,
		Labels: map[string]string{"io.aditor.managed": "true", "io.aditor.repo": r.ID},
	}
	e.rt.Containers["other"] = &podman.Info{Name: "other", State: "running", Running: true, Labels: map[string]string{}}
	e.rt.Named["aditor-home-"+r.ID] = true

	if err := e.d.MigrateLegacy(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.rt.Containers["aditor-x-"+r.ID]; ok {
		t.Error("the container of aditor is still there")
	}
	if _, ok := e.rt.Containers["other"]; !ok {
		t.Error("a container without the label of aditor was removed")
	}
	if !e.rt.Named[HomeVolume(r.ID)] {
		t.Errorf("the home volume was not copied to %s", HomeVolume(r.ID))
	}
	if !e.rt.Named["aditor-home-"+r.ID] || slices.Contains(e.rt.Volumes, "aditor-home-"+r.ID) {
		t.Error("the old home volume must stay")
	}

	// A second run finds nothing to do.
	if err := e.d.MigrateLegacy(ctx); err != nil {
		t.Fatal(err)
	}
	if e.rt.Copies != 1 {
		t.Fatalf("%d copies, want 1", e.rt.Copies)
	}

	// A copy that a stop cut off has the label but no done file: the next
	// start copies it again.
	if err := os.Remove(e.d.homeCopied(r.ID)); err != nil {
		t.Fatal(err)
	}
	if err := e.d.MigrateLegacy(ctx); err != nil {
		t.Fatal(err)
	}
	if e.rt.Copies != 2 {
		t.Fatalf("%d copies, want 2: the unfinished copy stayed", e.rt.Copies)
	}

	// A home volume that jad made, without the label, stays.
	if err := os.Remove(e.d.homeCopied(r.ID)); err != nil {
		t.Fatal(err)
	}
	delete(e.rt.CopyOf, HomeVolume(r.ID))
	if err := e.d.MigrateLegacy(ctx); err != nil {
		t.Fatal(err)
	}
	if e.rt.Copies != 2 {
		t.Fatal("a home volume of jad was copied over")
	}
}
