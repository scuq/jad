package guest

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"

	"github.com/scuq/aditor/internal/proto"
)

// replaySize is the terminal output that a session keeps for a daemon or a
// browser that connects later. 512 KiB holds some thousand lines, and 20
// sessions then cost 10 MiB at most.
const replaySize = 512 << 10

// session is one process on a pseudoterminal.
type session struct {
	srv *Server
	id  uint32
	cmd *exec.Cmd
	pty *os.File

	// Lock order: mu, then Server.wmu. Never Server.mu while mu is held.
	mu     sync.Mutex
	ring   []byte
	synced bool // the daemon has the replay buffer, so live output goes out
	meta   proto.SessionInfo
}

func (s *Server) startSession(p proto.SessionStart) (proto.SessionInfo, error) {
	if len(p.Argv) == 0 {
		return proto.SessionInfo{}, errors.New("session.start: empty argv")
	}
	if p.Cols == 0 || p.Rows == 0 {
		p.Cols, p.Rows = 80, 24
	}
	cmd := exec.Command(p.Argv[0], p.Argv[1:]...)
	cmd.Env = append(os.Environ(), p.Env...)
	cmd.Dir = p.Dir

	// The lock keeps the reaper away from the new process until it is in
	// the list of own processes.
	spawnMu.Lock()
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: p.Cols, Rows: p.Rows})
	if err == nil {
		ownPids[cmd.Process.Pid] = true
	}
	spawnMu.Unlock()
	if err != nil {
		return proto.SessionInfo{}, fmt.Errorf("session.start: %w", err)
	}

	s.mu.Lock()
	s.nextID++
	ss := &session{srv: s, id: s.nextID, cmd: cmd, pty: f, synced: true}
	ss.meta = proto.SessionInfo{
		ID: s.nextID, Name: p.Name, Kind: p.Kind, Argv: p.Argv, Running: true,
		Started: time.Now().Unix(), Cols: p.Cols, Rows: p.Rows,
	}
	s.sessions[ss.id] = ss
	s.mu.Unlock()
	go ss.readLoop()
	return ss.info(), nil
}

func (ss *session) info() proto.SessionInfo {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	return ss.meta
}

func (ss *session) setSynced(v bool) {
	ss.mu.Lock()
	ss.synced = v
	ss.mu.Unlock()
}

// readLoop moves the output of the process to the replay buffer and, when
// the daemon is in step, to the daemon. A slow daemon slows the process, as
// a slow terminal does.
func (ss *session) readLoop() {
	buf := make([]byte, 32<<10)
	for {
		n, err := ss.pty.Read(buf)
		if n > 0 {
			ss.mu.Lock()
			ss.ring = append(ss.ring, buf[:n]...)
			if over := len(ss.ring) - replaySize; over > 0 {
				ss.ring = append(ss.ring[:0], ss.ring[over:]...)
			}
			if ss.synced {
				_ = ss.srv.send(proto.TTerm, proto.Term(ss.id, buf[:n]))
			}
			ss.mu.Unlock()
		}
		if err != nil {
			break
		}
	}
	err := ss.cmd.Wait()
	spawnMu.Lock()
	delete(ownPids, ss.cmd.Process.Pid)
	spawnMu.Unlock()
	_ = ss.pty.Close()

	ss.mu.Lock()
	ss.meta.Running = false
	ss.meta.ExitCode = ss.cmd.ProcessState.ExitCode()
	if err != nil && ss.meta.ExitCode == 0 {
		ss.meta.ExitCode = -1
	}
	info := ss.meta
	ss.mu.Unlock()
	ss.srv.sendEvent(proto.TopicSessionExit, info)
}

// replay sends the buffer to the daemon and then lets live output pass. The
// lock makes the two one step, so the daemon gets each byte one time.
func (ss *session) replay() error {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	const chunk = 64 << 10
	for off := 0; off < len(ss.ring); off += chunk {
		end := min(off+chunk, len(ss.ring))
		if err := ss.srv.send(proto.TTerm, proto.Term(ss.id, ss.ring[off:end])); err != nil {
			return err
		}
	}
	ss.synced = true
	return nil
}

func (ss *session) write(data []byte) {
	_, _ = ss.pty.Write(data)
}

func (ss *session) resize(cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return errors.New("session.resize: zero size")
	}
	ss.mu.Lock()
	ss.meta.Cols, ss.meta.Rows = cols, rows
	ss.mu.Unlock()
	return pty.Setsize(ss.pty, &pty.Winsize{Cols: cols, Rows: rows})
}

// signal sends sig to the process group of the session. The process is the
// leader of its own session, so its group ID is its process ID.
func (ss *session) signal(sig syscall.Signal) error {
	if !ss.info().Running {
		return nil
	}
	return syscall.Kill(-ss.cmd.Process.Pid, sig)
}
