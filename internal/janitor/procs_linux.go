package janitor

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Processes returns the processes of jad and of aditor on this host, from
// /proc. known are the pids of the guests, with their repo; self is the
// pid of the daemon.
func Processes(known map[int]string, self int) []Process {
	es, err := os.ReadDir("/proc")
	if err != nil {
		return []Process{}
	}
	parent := map[int]int{}
	firstArg := map[int]string{}
	var list []Process
	for _, e := range es {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		dir := filepath.Join("/proc", e.Name())
		if b, err := os.ReadFile(filepath.Join(dir, "stat")); err == nil {
			// The name in parentheses can hold spaces: the fields start
			// after the last ")".
			if i := strings.LastIndexByte(string(b), ')'); i >= 0 {
				if f := strings.Fields(string(b[i+1:])); len(f) > 1 {
					parent[pid], _ = strconv.Atoi(f[1])
				}
			}
		}
		exe, err := os.Readlink(filepath.Join(dir, "exe"))
		if err != nil || !isOurs(baseName(exe)) {
			continue
		}
		args := ""
		if b, err := os.ReadFile(filepath.Join(dir, "cmdline")); err == nil {
			parts := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
			if len(parts) > 1 {
				firstArg[pid] = parts[1]
			}
			args = strings.Join(parts, " ")
			if len(args) > 200 {
				args = args[:200]
			}
		}
		list = append(list, Process{Pid: pid, Exe: exe, Args: args})
	}
	return classify(list, known, self, parent, firstArg)
}
