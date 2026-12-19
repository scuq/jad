package janitor

import "strings"

// Process is one process of jad or of aditor on this host.
type Process struct {
	Pid  int    `json:"pid"`
	Exe  string `json:"exe"`
	Args string `json:"args"`
	// Role is daemon (this daemon), guest, part (a child of a guest),
	// client (a command of the user), or unknown.
	Role string `json:"role"`
	Repo string `json:"repo,omitempty"`
}

// The roles of a process.
const (
	RoleDaemon  = "daemon"
	RoleGuest   = "guest"
	RolePart    = "part"
	RoleClient  = "client"
	RoleUnknown = "unknown"
)

// names are the executables of jad and of aditor.
var names = map[string]bool{
	"jad": true, "jad-guest": true, legacyName: true, legacyName + "-guest": true,
}

// isOurs reports that the base name of an executable is one of jad.
func isOurs(base string) bool {
	if names[base] {
		return true
	}
	return strings.HasPrefix(base, "jad-guest-") || strings.HasPrefix(base, legacyName+"-guest-")
}

// classify gives each process of jad its role. known are the pids of the
// guests, with their repo. self is the pid of this daemon. parent gives
// the parent pid of each process of the host.
func classify(list []Process, known map[int]string, self int, parent map[int]int, firstArg map[int]string) []Process {
	out := make([]Process, 0, len(list))
	for _, p := range list {
		switch {
		case p.Pid == self:
			p.Role = RoleDaemon
		case known[p.Pid] != "":
			p.Role, p.Repo = RoleGuest, known[p.Pid]
		default:
			for a, n := parent[p.Pid], 0; a > 1 && n < 64; a, n = parent[a], n+1 {
				if r := known[a]; r != "" {
					p.Role, p.Repo = RolePart, r
					break
				}
				if a == self {
					p.Role = RolePart
					break
				}
			}
		}
		if p.Role == "" {
			p.Role = RoleUnknown
			if base := baseName(p.Exe); (base == "jad" || base == legacyName) && firstArg[p.Pid] != "daemon" {
				p.Role = RoleClient
			}
		}
		out = append(out, p)
	}
	return out
}

func baseName(exe string) string {
	exe = strings.TrimSuffix(exe, " (deleted)")
	if i := strings.LastIndexByte(exe, '/'); i >= 0 {
		return exe[i+1:]
	}
	return exe
}
