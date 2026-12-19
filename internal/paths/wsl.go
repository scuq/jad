package paths

import (
	"os"
	"strings"
)

// osRelease is the kernel release file. Tests replace it.
var osRelease = "/proc/sys/kernel/osrelease"

// IsWSL reports whether jad runs in the Windows Subsystem for Linux.
// WSL sets WSL_DISTRO_NAME in each login, and its kernel release has
// "microsoft" in its name, also for a process that systemd starts.
func IsWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	b, err := os.ReadFile(osRelease)
	return err == nil && strings.Contains(strings.ToLower(string(b)), "microsoft")
}
