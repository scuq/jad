package guest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"

	"github.com/scuq/jad/internal/proto"
)

// replaySize is the terminal output that a session keeps for a daemon or a
// browser that connects later. 512 KiB holds some thousand lines, and 20
// sessions then cost 10 MiB at most.
const replaySize = 512 << 10

// session is one process on a pseudoterminal.
type session struct {
	srv  *Server
	id   uint32
	cmd  *exec.Cmd
	pty  *os.File  // nil for a chat
	out  io.Reader // the output: the pseudoterminal, or the pipe of a chat
	chat *chat     // the stream-json side of a chat; nil for a terminal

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
	var history []byte
	if p.Resume != "" {
		// Two resumes of one chat must not both pass the check.
		s.resumeMu.Lock()
		defer s.resumeMu.Unlock()
		var err error
		if history, err = s.resumeHistory(p); err != nil {
			return proto.SessionInfo{}, fmt.Errorf("session.start: %w", err)
		}
	}
	argv := p.Argv
	if p.Kind == "shell" {
		argv = shellArgv(argv)
	}
	var project map[string]mcpProject
	if p.Kind == KindChat {
		project = readMCPJSON(p.Dir)
		argv = chatArgv(argv, p.Resume, projectNames(project))
	}
	argv = pluginArgv(argv, p.Kind, s.plugin)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), p.Env...)
	cmd.Dir = p.Dir

	var (
		f   *os.File
		out io.Reader
		ch  *chat
		err error
	)
	// The lock keeps the reaper away from the new process until it is in
	// the list of own processes.
	spawnMu.Lock()
	if p.Kind == KindChat {
		out, ch, err = startChat(cmd)
	} else {
		f, err = pty.StartWithSize(cmd, &pty.Winsize{Cols: p.Cols, Rows: p.Rows})
		out = f
	}
	if err == nil {
		ownPids[cmd.Process.Pid] = true
	}
	spawnMu.Unlock()
	if err != nil {
		return proto.SessionInfo{}, fmt.Errorf("session.start: %w", err)
	}
	if ch != nil {
		// A resumed chat keeps its id, so it counts as open at once.
		ch.state.ClaudeID = p.Resume
		ch.setupMCP(p.Dir, cmd.Env, argv[0], project)
	}

	s.mu.Lock()
	s.nextID++
	ss := &session{srv: s, id: s.nextID, cmd: cmd, pty: f, out: out, chat: ch, synced: true}
	ss.meta = proto.SessionInfo{
		ID: s.nextID, Name: p.Name, Kind: p.Kind, Argv: argv, Running: true,
		Started: time.Now().Unix(), Cols: p.Cols, Rows: p.Rows,
	}
	s.sessions[ss.id] = ss
	s.mu.Unlock()
	if len(history) > 0 {
		ss.emit(history)
	}
	if ch != nil {
		ch.inject = ss.emit
		ch.start()
	}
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
		n, err := ss.out.Read(buf)
		if n > 0 {
			if ss.chat != nil {
				ss.emit(ss.chat.output(buf[:n]))
			} else {
				ss.emit(buf[:n])
			}
		}
		if err != nil {
			break
		}
	}
	if ss.chat != nil {
		ss.emit(ss.chat.flush())
	}
	err := ss.cmd.Wait()
	spawnMu.Lock()
	delete(ownPids, ss.cmd.Process.Pid)
	spawnMu.Unlock()
	if ss.pty != nil {
		_ = ss.pty.Close()
	} else {
		_ = ss.chat.in.Close()
		ss.chat.stopBtw()
	}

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

// emit puts output in the replay buffer and, when the daemon is in step,
// sends it to the daemon. The buffer of a chat starts at a line.
func (ss *session) emit(b []byte) {
	if len(b) == 0 {
		return
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.ring = append(ss.ring, b...)
	if over := len(ss.ring) - replaySize; over > 0 {
		cut := over
		if ss.chat != nil {
			if i := bytes.IndexByte(ss.ring[over:], '\n'); i >= 0 {
				cut = over + i + 1
			} else {
				cut = len(ss.ring)
			}
		}
		ss.ring = append(ss.ring[:0], ss.ring[cut:]...)
	}
	if !ss.synced {
		return
	}
	// A chat line can be larger than one frame.
	const chunk = 64 << 10
	for off := 0; off < len(b); off += chunk {
		if ss.srv.send(proto.TTerm, proto.Term(ss.id, b[off:min(off+chunk, len(b))])) != nil {
			return
		}
	}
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

// write passes terminal input to the process. A chat takes no raw input:
// only the commands of chatCmd reach its stdin.
func (ss *session) write(data []byte) {
	if ss.pty != nil {
		_, _ = ss.pty.Write(data)
	}
}

func (ss *session) resize(cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return errors.New("session.resize: zero size")
	}
	ss.mu.Lock()
	ss.meta.Cols, ss.meta.Rows = cols, rows
	ss.mu.Unlock()
	if ss.pty == nil {
		return nil
	}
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

// startChat starts cmd on pipes, in a session of its own as on a terminal,
// with stdout and stderr on one pipe.
func startChat(cmd *exec.Cmd) (io.Reader, *chat, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		_ = in.Close()
		return nil, nil, err
	}
	cmd.Stdout, cmd.Stderr = w, w
	err = cmd.Start()
	_ = w.Close()
	if err != nil {
		_ = r.Close()
		_ = in.Close()
		return nil, nil, err
	}
	return r, newChat(in), nil
}

// chatState returns the state of a chat.
func (ss *session) chatState() (proto.ChatState, error) {
	if ss.chat == nil {
		return proto.ChatState{}, fmt.Errorf("session %d is no chat", ss.id)
	}
	return ss.chat.stateCopy(), nil
}

// chatCmd passes one command of the browser to a chat.
func (ss *session) chatCmd(cmd proto.ChatCmd) error {
	if ss.chat == nil {
		return fmt.Errorf("session %d is no chat", ss.id)
	}
	if !ss.info().Running {
		return fmt.Errorf("session %d has exited", ss.id)
	}
	return ss.chat.do(cmd)
}
