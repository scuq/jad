package daemon

import (
	"path/filepath"

	"github.com/scuq/jad/internal/paths"
)

// defaultHost is the HostRunner of the host: launchd (ADR-015).
func defaultHost(p paths.Paths) HostRunner {
	return Launchd{Dir: filepath.Join(p.State, "launchd")}
}
