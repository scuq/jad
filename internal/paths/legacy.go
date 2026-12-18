package paths

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// LegacyName is the name of the project before jad (ADR-012).
const LegacyName = "aditor"

// MigrateLegacy moves the state and config directories of aditor to the
// names of jad. It moves a directory only if the jad directory does not
// exist yet, so it runs once, and a second run changes nothing. It returns
// the directories that it moved.
func MigrateLegacy(p Paths) ([]string, error) {
	var moved []string
	for _, dir := range []string{p.State, p.Config} {
		old := filepath.Join(filepath.Dir(dir), LegacyName)
		if _, err := os.Lstat(dir); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return moved, err
		}
		fi, err := os.Lstat(old)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return moved, err
		}
		if !fi.IsDir() {
			continue
		}
		if err := os.Rename(old, dir); err != nil {
			return moved, err
		}
		moved = append(moved, old)
	}
	return moved, nil
}
