// Package guest is the part of jad that runs in the repo container, as
// process 1. It holds the terminal sessions, so they outlive a connection to
// the daemon, and it pipes proxy connections to the egress socket.
package guest

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/scuq/jad/internal/proto"
	"github.com/scuq/jad/internal/version"
)

// Config says where the guest finds the daemon.
type Config struct {
	CtlSocket    string // unix socket of the daemon for this instance
	EgressSocket string // unix socket of the proxy of this instance
	ReqSocket    string // unix socket for secrets and requests
	FwdSocket    string // unix socket of the port forwards; empty for none
	ProxyListen  string // TCP address in the container for the proxy; empty for none
	WorkDir      string // the repo, for the file methods and the watch; empty for none
	Home         string // the home directory, for the login files; empty for none
	SkillsDir    string // the read-only host skills (ADR-009); empty for none
	// HostMode is a guest that runs on the host, not in a container
	// (ADR-014). Home is then the real home of the user: the guest refuses
	// to read or write a file there for the daemon.
	HostMode bool
}

// RunDirEnv names the directory of the sockets of a guest on the host, for
// the guest and for creds and request in its sessions (ADR-014).
const RunDirEnv = "JAD_RUN_DIR"

// HostConfig is the layout of a guest on the host: the sockets are in
// runDir, the repo is workDir, and there is no proxy and no skills mount.
func HostConfig(runDir, workDir string) Config {
	home, _ := os.UserHomeDir()
	return Config{
		CtlSocket:    filepath.Join(runDir, "ctl.sock"),
		EgressSocket: filepath.Join(runDir, "egress.sock"),
		ReqSocket:    filepath.Join(runDir, "req.sock"),
		WorkDir:      workDir,
		Home:         home,
		HostMode:     true,
	}
}

// DefaultConfig is the layout in a repo container. In a session of a guest
// on the host, RunDirEnv gives the directory of the sockets.
func DefaultConfig() Config {
	if dir := os.Getenv(RunDirEnv); filepath.IsAbs(dir) {
		c := HostConfig(dir, "")
		c.WorkDir = "/work"
		return c
	}
	home, _ := os.UserHomeDir()
	return Config{
		CtlSocket:    "/run/jad/ctl.sock",
		EgressSocket: "/run/jad/egress.sock",
		ReqSocket:    "/run/jad/req.sock",
		FwdSocket:    "/run/jad/fwd.sock",
		ProxyListen:  "127.0.0.1:3128",
		WorkDir:      "/work",
		Home:         home,
		SkillsDir:    "/skills",
	}
}

// Server is the guest.
type Server struct {
	cfg Config

	// conn is nil while no daemon is connected. It is atomic because a
	// session sends while it holds its own lock, and must not take mu.
	conn atomic.Pointer[net.Conn]
	wmu  sync.Mutex // serializes frames on conn

	mu       sync.Mutex // sessions and nextID
	resumeMu sync.Mutex // one resume of a chat at a time
	sessions map[uint32]*session
	nextID   uint32

	root *os.Root // the work directory; nil without one

	plugin string // the Claude Code plugin with the jad skill; "" for none

	lmu     sync.Mutex // lsps and lspNext
	lsps    map[uint32]*lspServer
	lspNext uint32
}

// New returns a guest that does nothing until Run.
func New(cfg Config) *Server {
	s := &Server{cfg: cfg, sessions: map[uint32]*session{}, lsps: map[uint32]*lspServer{}}
	if cfg.WorkDir != "" {
		// Without the root, the file methods fail and sessions still run.
		s.root, _ = os.OpenRoot(cfg.WorkDir)
	}
	return s
}

// Run serves until SIGTERM or SIGINT. Then it ends all sessions.
func (s *Server) Run() error {
	for _, err := range linkSkills(s.cfg.SkillsDir, s.cfg.Home) {
		fmt.Fprintln(os.Stderr, "jad-guest:", err)
	}
	if !s.cfg.HostMode && s.cfg.Home != "" {
		var err error
		if s.plugin, err = writeJadSkill(s.cfg.Home); err != nil {
			fmt.Fprintln(os.Stderr, "jad-guest: jad skill:", err)
		}
		if s.cfg.WorkDir != "" {
			found, err := turnOffAibox(s.cfg.WorkDir, s.cfg.Home)
			for _, a := range found {
				fmt.Fprintf(os.Stderr, "jad-guest: the aibox skill %s for %s is off: %s\n", a.Name, a.Agent, a.Path)
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, "jad-guest: aibox skills:", err)
			}
		}
	}
	if s.cfg.ProxyListen != "" {
		l, err := net.Listen("tcp", s.cfg.ProxyListen)
		if err != nil {
			return err
		}
		defer l.Close()
		go s.pipeLoop(l)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	go reapLoop()
	go s.dialLoop()
	done := make(chan struct{})
	defer close(done)
	if s.cfg.Home != "" {
		go s.colorLoop(done)
	}
	if !s.cfg.HostMode {
		go s.portLoop(done)
	}
	if s.root != nil {
		go func() {
			_ = watchTree(s.cfg.WorkDir, func(c proto.FsChange) { s.sendEvent(proto.TopicFsChange, c) }, done)
		}()
	}
	<-stop
	s.endSessions()
	return nil
}

// dialLoop keeps one connection to the daemon. The wait between tries grows
// from 100 ms to 2 s: a daemon restart takes less than a second, and a
// stopped daemon must not cost CPU time.
func (s *Server) dialLoop() {
	wait := 100 * time.Millisecond
	for {
		c, err := net.Dial("unix", s.cfg.CtlSocket)
		if err != nil {
			time.Sleep(wait)
			if wait < 2*time.Second {
				wait *= 2
			}
			continue
		}
		wait = 100 * time.Millisecond
		s.serve(c)
	}
}

// serve handles one connection until it ends.
func (s *Server) serve(c net.Conn) {
	defer c.Close()
	if err := proto.WriteJSON(c, proto.THello, proto.Hello{Proto: version.Proto, Version: version.Version}); err != nil {
		return
	}
	// A new daemon knows nothing of the sessions. Each session holds its
	// output back until the daemon asks for the replay buffer.
	for _, ss := range s.list() {
		ss.setSynced(false)
	}
	s.conn.Store(&c)
	defer s.conn.Store(nil)
	defer s.lspStopAll()

	for {
		t, payload, err := proto.Read(c)
		if err != nil {
			return
		}
		switch t {
		case proto.TTerm:
			id, data, err := proto.SplitTerm(payload)
			if err != nil {
				return
			}
			if ss := s.session(id); ss != nil {
				ss.write(data)
			}
		case proto.TReq:
			var req proto.Req
			if err := json.Unmarshal(payload, &req); err != nil {
				return
			}
			// In a goroutine: a replay can block on a slow daemon, and
			// terminal input must still pass.
			go s.answer(req)
		default:
			return
		}
	}
}

// send writes one frame to the daemon. Without a daemon it reports an error.
func (s *Server) send(t proto.Type, payload []byte) error {
	c := s.conn.Load()
	if c == nil {
		return errors.New("no daemon")
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	return proto.Write(*c, t, payload)
}

func (s *Server) sendEvent(topic string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	b, _ := json.Marshal(proto.Event{Topic: topic, Data: raw})
	_ = s.send(proto.TEvent, b)
}

func (s *Server) answer(req proto.Req) {
	result, err := s.call(req.Method, req.Params)
	resp := proto.Resp{ID: req.ID}
	if err != nil {
		resp.Error = err.Error()
	} else if result != nil {
		resp.Result, err = json.Marshal(result)
		if err != nil {
			resp.Error = err.Error()
		}
	}
	b, _ := json.Marshal(resp)
	if len(b)+1 > proto.MaxFrame {
		// Without an answer, the call of the daemon waits until its timeout.
		b, _ = json.Marshal(proto.Resp{ID: req.ID, Error: "the answer is larger than one frame"})
	}
	_ = s.send(proto.TResp, b)
}

func (s *Server) call(method string, params json.RawMessage) (any, error) {
	switch method {
	case proto.MPing:
		return nil, nil
	case proto.MHomeRead:
		var p proto.HomeRead
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return s.readHome(p)
	case proto.MHomeWrite:
		var p proto.HomeWrite
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return nil, s.writeHome(p)
	case proto.MSessionStart:
		var p proto.SessionStart
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return s.startSession(p)
	case proto.MSessionList:
		list := []proto.SessionInfo{}
		for _, ss := range s.list() {
			list = append(list, ss.info())
		}
		return list, nil
	case proto.MSessionReplay, proto.MSessionRemove:
		var p proto.SessionRef
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		ss := s.session(p.ID)
		if ss == nil {
			return nil, fmt.Errorf("no session %d", p.ID)
		}
		if method == proto.MSessionReplay {
			return nil, ss.replay()
		}
		if ss.info().Running {
			return nil, fmt.Errorf("session %d runs", p.ID)
		}
		s.mu.Lock()
		delete(s.sessions, p.ID)
		s.mu.Unlock()
		return nil, nil
	case proto.MSessionResize:
		var p proto.SessionResize
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		ss := s.session(p.ID)
		if ss == nil {
			return nil, fmt.Errorf("no session %d", p.ID)
		}
		return nil, ss.resize(p.Cols, p.Rows)
	case proto.MChatCmd:
		var p proto.ChatCmd
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		ss := s.session(p.ID)
		if ss == nil {
			return nil, fmt.Errorf("no session %d", p.ID)
		}
		return nil, ss.chatCmd(p)
	case proto.MChatState:
		var p proto.SessionRef
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		ss := s.session(p.ID)
		if ss == nil {
			return nil, fmt.Errorf("no session %d", p.ID)
		}
		return ss.chatState()
	case proto.MChatHistory:
		var p proto.ChatHistoryReq
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return s.chatHistory(p)
	case proto.MSessionSignal:
		var p proto.SessionSignal
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		ss := s.session(p.ID)
		if ss == nil {
			return nil, fmt.Errorf("no session %d", p.ID)
		}
		return nil, ss.signal(syscall.Signal(p.Signal))
	case proto.MFsList, proto.MFsRead, proto.MFsBytes:
		var p proto.FsPath
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		switch method {
		case proto.MFsList:
			return s.fsList(p.Path)
		case proto.MFsBytes:
			rel, data, err := s.readFile(p.Path)
			return proto.FsBytes{Path: rel, Data: data}, err
		}
		return s.fsRead(p.Path)
	case proto.MLspStart:
		var p proto.LspStart
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return s.lspStart(p.Lang)
	case proto.MLspSend:
		var p proto.LspMsg
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return nil, s.lspSend(p)
	case proto.MLspStop:
		var p proto.LspID
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return nil, s.lspStop(p.ID)
	case proto.MPortList:
		return s.ports(), nil
	case proto.MPortDial:
		var p proto.PortDial
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return nil, s.dialPort(p)
	case proto.MGitStatus:
		return s.gitStatus()
	case proto.MGitHead:
		var p proto.FsPath
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return s.gitHead(p.Path)
	case proto.MFsFiles:
		return s.fsFiles()
	case proto.MFsSearch:
		var p proto.FsSearch
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return s.fsSearch(p)
	case proto.MFsWrite:
		var p proto.FsWrite
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return s.fsWrite(p)
	}
	return nil, fmt.Errorf("unknown method %q", method)
}

// list returns the sessions, ordered by ID.
func (s *Server) list() []*session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*session, 0, len(s.sessions))
	for _, ss := range s.sessions {
		out = append(out, ss)
	}
	slices.SortFunc(out, func(a, b *session) int { return cmp.Compare(a.id, b.id) })
	return out
}

func (s *Server) session(id uint32) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions[id]
}

// endSessions sends SIGHUP to all sessions, as a closed terminal does, and
// gives them one second to end.
func (s *Server) endSessions() {
	list := s.list()
	for _, ss := range list {
		_ = ss.signal(syscall.SIGHUP)
	}
	deadline := time.Now().Add(time.Second)
	for _, ss := range list {
		for ss.info().Running && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		_ = ss.signal(syscall.SIGKILL)
	}
}

// pipeLoop gives each TCP connection on l a connection to the egress socket.
// The proxy in the daemon does the policy. The guest only moves bytes.
func (s *Server) pipeLoop(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			u, err := net.Dial("unix", s.cfg.EgressSocket)
			if err != nil {
				return
			}
			defer u.Close()
			Pipe(c, u)
		}()
	}
}

// Pipe copies both ways between a and b until both directions end. It passes
// a half-close on, so a peer that waits for end-of-file gets it.
func Pipe(a, b net.Conn) {
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(a, b)
		closeWrite(a)
		close(done)
	}()
	_, _ = io.Copy(b, a)
	closeWrite(b)
	<-done
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
		return
	}
	_ = c.Close()
}
