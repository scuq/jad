package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/scuq/aditor/assets"
	"github.com/scuq/aditor/internal/daemon"
	"github.com/scuq/aditor/internal/paths"
	"github.com/scuq/aditor/internal/podman"
)

// baseImage is the image of the embedded recipe. The overlay builds on it
// (ADR-007).
const baseImage = "localhost/aditor-base:latest"

// overlayExample is what "aditor image init" writes.
const overlayExample = `# The local layer of the aditor image (ADR-007). "aditor image build" builds
# the base from the recipe of the binary, then this file on top of it, with
# this directory as the build context. An upgrade builds both again.
#
# The last stage must come FROM ${BASE}, and the image must end as the user
# aditor, so the guest, the user and the hardening of the base stay.
ARG BASE
FROM ${BASE}

USER root
# RUN apt-get update && apt-get install -y --no-install-recommends \
#         postgresql-client \
#     && rm -rf /var/lib/apt/lists/*
USER aditor
`

func cmdImage(args []string) int {
	usage := "usage: aditor image build [--no-cache] [--tag REF] | aditor image init"
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "init":
		return cmdImageInit()
	case "build":
	default:
		fmt.Fprintln(os.Stderr, usage)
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

func cmdImageInit() int {
	dir := overlayDir()
	path := filepath.Join(dir, "Containerfile")
	if _, err := os.Stat(path); err == nil {
		return fail("%s exists: edit it", path)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fail("%v", err)
	}
	if err := os.WriteFile(path, []byte(overlayExample), 0o644); err != nil {
		return fail("%v", err)
	}
	fmt.Printf("wrote %s: edit it, then run: aditor image build\n", path)
	return 0
}

// overlayDir is the build context of the local layer. It does not need
// XDG_RUNTIME_DIR, so it works outside a user session too.
func overlayDir() string {
	if p, err := paths.Resolve(); err == nil {
		return p.ImageOverlay()
	}
	cfg := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(cfg) {
		home, _ := os.UserHomeDir()
		cfg = filepath.Join(home, ".config")
	}
	return paths.Paths{Config: filepath.Join(cfg, "aditor")}.ImageOverlay()
}

// overlayHash is the hash of the overlay directory, or "" if it has no
// Containerfile.
func overlayHash(dir string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, "Containerfile")); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	h := sha256.New()
	// WalkDir walks in lexical order, so the hash is stable.
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		switch {
		case e.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "l %s\x00%s\x00", rel, target)
		case e.Type().IsRegular():
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "f %s\x00%d\x00", rel, len(data))
			h.Write(data)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// checkOverlay checks a Containerfile of the overlay: the last stage must
// come from the base, directly or through stages that do, and the last USER
// of that stage, if any, must be aditor.
func checkOverlay(text string) error {
	isBase := func(ref string) bool {
		return ref == "$BASE" || ref == "${BASE}" || ref == baseImage
	}
	fromBase := map[string]bool{} // stage name -> comes from the base
	stages, last, user := 0, false, ""
	for _, line := range instructions(text) {
		f := strings.Fields(line)
		switch strings.ToUpper(f[0]) {
		case "FROM":
			args := f[1:]
			for len(args) > 0 && strings.HasPrefix(args[0], "--") {
				args = args[1:]
			}
			if len(args) == 0 {
				return fmt.Errorf("FROM without an image: %q", line)
			}
			last = isBase(args[0]) || fromBase[strings.ToLower(args[0])]
			if len(args) == 3 && strings.EqualFold(args[1], "AS") {
				fromBase[strings.ToLower(args[2])] = last
			}
			stages++
			user = ""
		case "USER":
			if len(f) > 1 {
				user = f[1]
			}
		}
	}
	if stages == 0 {
		return errors.New("no FROM: the overlay must start with ARG BASE and FROM ${BASE}")
	}
	if !last {
		return errors.New("the last stage must come FROM ${BASE}, the base image of aditor")
	}
	if u, _, _ := strings.Cut(user, ":"); user != "" && u != "aditor" && u != "1000" {
		return fmt.Errorf("the image ends as the user %q: end with USER aditor", user)
	}
	return nil
}

// instructions returns the instructions of a Containerfile, with the
// continuation lines joined and without comments and blank lines.
func instructions(text string) []string {
	var out []string
	var cur strings.Builder
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if s, ok := strings.CutSuffix(line, "\\"); ok {
			cur.WriteString(s + " ")
			continue
		}
		cur.WriteString(line)
		out = append(out, cur.String())
		cur.Reset()
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// buildImage builds the base from the embedded recipe, then the overlay on
// top of it as tag, or gives the base the name tag if there is no overlay.
func buildImage(ctx context.Context, noCache bool, tag string) error {
	dir := overlayDir()
	ovl, err := overlayHash(dir)
	if err != nil {
		return fmt.Errorf("overlay %s: %w", dir, err)
	}
	if ovl != "" {
		// Check before the long build of the base.
		text, err := os.ReadFile(filepath.Join(dir, "Containerfile"))
		if err != nil {
			return err
		}
		if err := checkOverlay(string(text)); err != nil {
			return fmt.Errorf("%s: %w", filepath.Join(dir, "Containerfile"), err)
		}
	}
	ctxDir, err := os.MkdirTemp("", "aditor-image-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(ctxDir)
	if err := assets.WriteContext(ctxDir); err != nil {
		return err
	}
	cli := podman.NewCLI()
	labels := map[string]string{podman.LabelRecipe: assets.RecipeHash()}
	if err := cli.Build(ctx, ctxDir, baseImage, labels, nil, noCache, os.Stdout); err != nil {
		return err
	}
	fmt.Printf("built %s (recipe %s)\n", baseImage, assets.RecipeHash())
	if ovl == "" {
		if err := cli.Tag(ctx, baseImage, tag); err != nil {
			return err
		}
		fmt.Printf("tagged %s (no overlay in %s)\n", tag, dir)
		return nil
	}
	labels = map[string]string{podman.LabelOverlay: ovl}
	if err := cli.Build(ctx, dir, tag, labels, map[string]string{"BASE": baseImage}, noCache, os.Stdout); err != nil {
		return fmt.Errorf("overlay: %w", err)
	}
	fmt.Printf("built %s (overlay %s from %s)\n", tag, ovl, dir)
	return nil
}

// imageState says whether the image exists, and whether it has the recipe
// of this binary and the overlay on disk.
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
	have, err := cli.ImageLabel(ctx, ref, podman.LabelOverlay)
	if err != nil {
		return true, false, err
	}
	want, err := overlayHash(overlayDir())
	if err != nil {
		return true, false, err
	}
	return true, recipe == assets.RecipeHash() && have == want, nil
}

// imageMode is the --image flag of install.
type imageMode string

const (
	imageAuto   imageMode = "auto"   // build when missing or out of date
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
