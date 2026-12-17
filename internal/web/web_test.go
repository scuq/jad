package web

import (
	"io/fs"
	"testing"
)

func TestIndexIsEmbedded(t *testing.T) {
	if _, err := fs.Stat(FS(), "index.html"); err != nil {
		t.Fatalf("index.html is not in the embedded client: %v", err)
	}
}
