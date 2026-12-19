package daemon

import "github.com/scuq/jad/internal/paths"

// defaultHost is the HostRunner of the host: the systemd user manager.
func defaultHost(paths.Paths) HostRunner { return Systemd{} }
