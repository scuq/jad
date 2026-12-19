package paths

import (
	"errors"
	"os"
	"path/filepath"
)

// runtimeDir returns the directory of the sockets. XDG_RUNTIME_DIR is
// necessary: without a systemd user session there is no place for them.
func runtimeDir(string) (string, error) {
	rt := os.Getenv("XDG_RUNTIME_DIR")
	if rt == "" {
		return "", errors.New("XDG_RUNTIME_DIR is not set: jad needs a systemd user session")
	}
	return filepath.Join(rt, "jad"), nil
}
