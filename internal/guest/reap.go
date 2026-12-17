package guest

import (
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Process 1 gets every orphan of the container as a child and must wait for
// it, or it stays as a zombie. A wait for "any child" takes the exit status
// away from os/exec, so the reaper waits only for processes that are not in
// ownPids.
var (
	spawnMu sync.Mutex
	ownPids = map[int]bool{}
)

func reapLoop() {
	if os.Getpid() != 1 {
		return
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGCHLD)
	tick := time.NewTicker(10 * time.Second)
	for {
		select {
		case <-ch:
		case <-tick.C:
		}
		reapOrphans()
	}
}

func reapOrphans() {
	spawnMu.Lock()
	defer spawnMu.Unlock()
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == 1 || ownPids[pid] {
			continue
		}
		stat, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if err != nil {
			continue
		}
		// The fields after the last ")" are: state, parent, and more. The
		// name of the process, before it, can hold spaces.
		i := strings.LastIndexByte(string(stat), ')')
		f := strings.Fields(string(stat[i+1:]))
		if i < 0 || len(f) < 2 || f[0] != "Z" || f[1] != "1" {
			continue
		}
		var ws syscall.WaitStatus
		_, _ = syscall.Wait4(pid, &ws, syscall.WNOHANG, nil)
	}
}
