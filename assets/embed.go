// Package assets holds the recipe of the container image. The aditor binary
// builds the image with no other files.
package assets

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"os"
	"path/filepath"
)

//go:embed Containerfile gitconfig
var fs embed.FS

// files is the build context, in a fixed order for the hash.
var files = []string{"Containerfile", "gitconfig"}

// RecipeHash is the first 16 hex characters of the SHA-256 of the build
// context. The build puts it on the image as io.aditor.recipe.
func RecipeHash() string {
	h := sha256.New()
	for _, name := range files {
		data, err := fs.ReadFile(name)
		if err != nil {
			panic(err) // The embed directive names each file.
		}
		h.Write([]byte(name + "\x00"))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// WriteContext writes the build context into dir.
func WriteContext(dir string) error {
	for _, name := range files {
		data, err := fs.ReadFile(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
