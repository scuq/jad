package guest

import (
	"os"
	"syscall"
)

// watchCost is the share of the watch budget for one directory. kqueue,
// the backend of fsnotify on macOS, opens one file descriptor for the
// directory and one for each entry in it.
func watchCost(dir string) int {
	es, err := os.ReadDir(dir)
	if err != nil {
		return 1
	}
	return len(es) + 1
}

// watchBudget is half the limit of open files: the sessions, the sockets,
// and the files that kqueue opens for new entries need the other half.
// Without the budget, a large repo uses all file descriptors and each new
// session fails with "too many open files".
func watchBudget() int {
	var r syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &r); err != nil || r.Cur < 256 {
		return 64
	}
	return int(min(r.Cur/2, uint64(maxWatch)))
}
