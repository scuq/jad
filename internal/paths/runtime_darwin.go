package paths

import (
	"os"
	"path/filepath"
)

// runtimeDir returns the directory of the sockets. macOS has no
// XDG_RUNTIME_DIR, so the directory is below ~/Library/Caches (ADR-015).
// The path stays short: a unix socket path on macOS has at most 103 bytes.
func runtimeDir(home string) (string, error) {
	if rt := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(rt) {
		return filepath.Join(rt, "jad"), nil
	}
	return filepath.Join(home, "Library", "Caches", "jad", "run"), nil
}
