package guest

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/scuq/jad/internal/proto"
)

// codexRollout matches the transcript that Codex keeps open while it runs:
// ~/.codex/sessions/YYYY/MM/DD/rollout-TIME-UUID.jsonl. The UUID is the id
// that "codex resume" takes. The file is internal to Codex: without it, a
// Codex session starts again without its conversation after a restart.
var codexRollout = regexp.MustCompile(`/\.codex/sessions/.*/rollout-.*-([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\.jsonl$`)

// codexResume finds the session id of a running Codex session through the
// open files of its process group, and tells the daemon when it changes.
func (s *Server) codexResume(ss *session) {
	ss.mu.Lock()
	running := ss.meta.Running
	ss.mu.Unlock()
	if !running || ss.cmd == nil || ss.cmd.Process == nil {
		return
	}
	id := openRollout("/proc", ss.cmd.Process.Pid)
	if id == "" {
		return
	}
	ss.mu.Lock()
	changed := ss.meta.Resume != id
	ss.meta.Resume = id
	info := ss.meta
	ss.mu.Unlock()
	if changed {
		s.sendEvent(proto.TopicSessionMeta, info)
	}
}

// openRollout returns the id of the rollout file that a process of the
// process group pgid has open, or "".
func openRollout(proc string, pgid int) string {
	dirs, _ := os.ReadDir(proc)
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil || processGroup(proc, pid) != pgid {
			continue
		}
		fds, _ := os.ReadDir(filepath.Join(proc, d.Name(), "fd"))
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(proc, d.Name(), "fd", fd.Name()))
			if err != nil {
				continue
			}
			if m := codexRollout.FindStringSubmatch(link); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

// processGroup returns the process group of pid from /proc/PID/stat, or 0.
func processGroup(proc string, pid int) int {
	b, err := os.ReadFile(filepath.Join(proc, strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0
	}
	// The command name in parentheses can hold spaces: the fields start
	// after the last ")". Then state, ppid, pgrp.
	i := strings.LastIndexByte(string(b), ')')
	if i < 0 {
		return 0
	}
	f := strings.Fields(string(b[i+1:]))
	if len(f) < 3 {
		return 0
	}
	g, _ := strconv.Atoi(f[2])
	return g
}
