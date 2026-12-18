package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/scuq/aditor/assets"
	"github.com/scuq/aditor/internal/daemon"
	"github.com/scuq/aditor/internal/podman"
)

func cmdImage(args []string) int {
	if len(args) == 0 || args[0] != "build" {
		fmt.Fprintln(os.Stderr, "usage: aditor image build [--no-cache] [--tag REF]")
		return 2
	}
	fs := flag.NewFlagSet("image build", flag.ContinueOnError)
	noCache := fs.Bool("no-cache", false, "build all layers again")
	tag := fs.String("tag", daemon.DefaultImage, "the image reference")
	if fs.Parse(args[1:]) != nil {
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := buildImage(ctx, *noCache, *tag); err != nil {
		return fail("image build: %v", err)
	}
	return 0
}

// buildImage builds the image tag from the embedded recipe.
func buildImage(ctx context.Context, noCache bool, tag string) error {
	dir, err := os.MkdirTemp("", "aditor-image-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := assets.WriteContext(dir); err != nil {
		return err
	}
	labels := map[string]string{podman.LabelRecipe: assets.RecipeHash()}
	if err := podman.NewCLI().Build(ctx, dir, tag, labels, noCache, os.Stdout); err != nil {
		return err
	}
	fmt.Printf("built %s (recipe %s)\n", tag, assets.RecipeHash())
	return nil
}

// imageState says whether the image exists and whether it has the recipe
// of this binary.
func imageState(ctx context.Context, ref string) (exists, current bool, err error) {
	cli := podman.NewCLI()
	exists, err = cli.ImageExists(ctx, ref)
	if err != nil || !exists {
		return exists, false, err
	}
	recipe, err := cli.ImageLabel(ctx, ref, podman.LabelRecipe)
	if err != nil {
		return true, false, err
	}
	return true, recipe == assets.RecipeHash(), nil
}

// imageMode is the --image flag of install.
type imageMode string

const (
	imageAuto   imageMode = "auto"   // build when missing or of an older recipe
	imageAlways imageMode = "always" // build each time
	imageNever  imageMode = "never"  // never build
)

func parseImageMode(s string) (imageMode, error) {
	switch m := imageMode(s); m {
	case imageAuto, imageAlways, imageNever:
		return m, nil
	}
	return "", fmt.Errorf("--image must be auto, always or never, not %q", s)
}

// needBuild says whether install builds the image.
func (m imageMode) needBuild(exists, current bool) bool {
	switch m {
	case imageAlways:
		return true
	case imageAuto:
		return !exists || !current
	}
	return false
}
