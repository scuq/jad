package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/scuq/jad/internal/guestclient"
	"github.com/scuq/jad/internal/proto"
	"github.com/scuq/jad/internal/registry"
)

// ErrNoSession reports a session that the daemon has no output of.
var ErrNoSession = errors.New("no such session")

const (
	// termRing is the output of one session that the daemon keeps for a
	// browser that attaches. It is the size of the replay buffer of the
	// guest, so a replay fills it.
	termRing = 512 << 10
	// termQueue is the output chunks that wait for one slow browser. A full
	// queue ends the subscription, and the browser gets the buffer again.
	termQueue = 64
	// maxTerms limits the buffers of one repo, because the session IDs
	// come from the guest.
	maxTerms = 64
)

// EndReason tells why the output of a TermSub ended.
type EndReason int

// The reasons.
const (
	EndResync EndReason = iota + 1 // the browser fell behind, or the guest connected again: attach again
	EndExit                        // the process of the session ended
	EndGone                        // the session or the container is gone, or the browser detached
)

type termKey struct {
	repo string
	id   uint32
}

// termBuf is the output of one session.
type termBuf struct {
	mu     sync.Mutex
	ring   []byte
	subs   map[*TermSub]struct{}
	exited bool
	code   int
}

// TermSub gets the output of one session after the snapshot. C closes when
// the subscription ends. Reason then tells why.
type TermSub struct {
	C      <-chan []byte
	c      chan []byte
	buf    *termBuf
	reason EndReason
	code   int
}

// Reason returns why C closed, and the exit code for EndExit. Call it only
// after C closed.
func (s *TermSub) Reason() (EndReason, int) { return s.reason, s.code }

// Close ends the subscription. It is safe to call more than one time.
func (s *TermSub) Close() {
	s.buf.mu.Lock()
	defer s.buf.mu.Unlock()
	s.buf.endLocked(s, EndGone, 0)
}

func (b *termBuf) endLocked(s *TermSub, r EndReason, code int) {
	if _, ok := b.subs[s]; !ok {
		return
	}
	delete(b.subs, s)
	s.reason, s.code = r, code
	close(s.c)
}

func (b *termBuf) endAllLocked(r EndReason, code int) {
	for s := range b.subs {
		b.endLocked(s, r, code)
	}
}

// write adds output. It never blocks: the read goroutine of the guest
// connection calls it.
func (b *termBuf) write(p []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ring = append(b.ring, p...)
	if over := len(b.ring) - termRing; over > 0 {
		b.ring = append(b.ring[:0], b.ring[over:]...)
	}
	if len(b.subs) == 0 {
		return
	}
	cp := bytes.Clone(p)
	for s := range b.subs {
		select {
		case s.c <- cp:
		default:
			b.endLocked(s, EndResync, 0)
		}
	}
}

func (b *termBuf) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ring = b.ring[:0]
	b.exited, b.code = false, 0
	b.endAllLocked(EndResync, 0)
}

func (b *termBuf) exit(code int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.exited, b.code = true, code
	b.endAllLocked(EndExit, code)
}

// term returns the buffer of a session. With create, it makes a missing
// buffer, up to maxTerms for each repo.
func (d *Daemon) term(repo string, id uint32, create bool) *termBuf {
	d.tmu.Lock()
	defer d.tmu.Unlock()
	k := termKey{repo, id}
	if b := d.terms[k]; b != nil || !create {
		return b
	}
	n := 0
	for k := range d.terms {
		if k.repo == repo {
			n++
		}
	}
	if n >= maxTerms {
		return nil
	}
	b := &termBuf{subs: map[*TermSub]struct{}{}}
	d.terms[k] = b
	return b
}

// dropTerms removes the buffers of the repo for which drop reports true,
// or all buffers of the repo if drop is nil.
func (d *Daemon) dropTerms(repo string, drop func(uint32) bool) {
	d.tmu.Lock()
	var gone []*termBuf
	for k, b := range d.terms {
		if k.repo == repo && (drop == nil || drop(k.id)) {
			gone = append(gone, b)
			delete(d.terms, k)
		}
	}
	d.tmu.Unlock()
	for _, b := range gone {
		b.mu.Lock()
		b.endAllLocked(EndGone, 0)
		b.mu.Unlock()
	}
}

func (d *Daemon) termIDs(repo string) map[uint32]bool {
	d.tmu.Lock()
	defer d.tmu.Unlock()
	ids := map[uint32]bool{}
	for k := range d.terms {
		if k.repo == repo {
			ids[k.id] = true
		}
	}
	return ids
}

// TermState is the output of a session when a browser attaches.
type TermState struct {
	Snapshot []byte
	Exited   bool
	ExitCode int
}

// Attach returns the kept output of a session and a subscription to the
// output that follows. The two are one step, so the browser gets each byte
// one time. For a session that ended, the subscription is nil.
func (d *Daemon) Attach(repo string, id uint32) (TermState, *TermSub, error) {
	if _, ok := d.reg.Get(repo); !ok {
		return TermState{}, nil, registry.ErrNotFound
	}
	b := d.term(repo, id, false)
	if b == nil {
		return TermState{}, nil, ErrNoSession
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	st := TermState{Snapshot: bytes.Clone(b.ring), Exited: b.exited, ExitCode: b.code}
	if b.exited {
		return st, nil, nil
	}
	c := make(chan []byte, termQueue)
	s := &TermSub{C: c, c: c, buf: b}
	b.subs[s] = struct{}{}
	return st, s, nil
}

// Input sends keyboard input to a session.
func (d *Daemon) Input(repo string, id uint32, data []byte) error {
	c, err := d.guest(repo)
	if err != nil {
		return err
	}
	return c.Input(id, data)
}

// ErrChat reports a chat command that the guest refused: a bad command, a
// session that is no chat, or an answer to no open permission request.
var ErrChat = errors.New("chat")

// Chat passes one command of the user to a chat session (ADR-010). The
// guest builds the stream-json input from it. The audit log gets the
// permission answers and mode changes, never the text of a message.
func (d *Daemon) Chat(ctx context.Context, repo string, id uint32, cmd proto.ChatCmd) error {
	c, err := d.guest(repo)
	if err != nil {
		return err
	}
	cmd.ID = id
	if b, err := json.Marshal(cmd); err != nil || len(b) > proto.MaxFrame-4096 {
		return fmt.Errorf("%w: the message and its files are too large", ErrChat)
	}
	// A bad value is refused here and recorded cut to 100 bytes.
	if err = checkChatCmd(cmd); err == nil {
		err = c.Call(ctx, proto.MChatCmd, cmd, nil)
		if err != nil {
			err = fmt.Errorf("%w: %w", ErrChat, err)
		}
	}
	// The audit log never gets the text, the names or the content of files.
	switch cmd.Op {
	case proto.ChatPerm:
		d.record("user", "chat.perm", repo, map[string]any{"session": id, "request": cutAudit(cmd.Request), "allow": cmd.Allow, "answers": len(cmd.Answers)}, err)
	case proto.ChatMode:
		d.record("user", "chat.mode", repo, map[string]any{"session": id, "mode": cutAudit(cmd.Mode)}, err)
	case proto.ChatModel:
		d.record("user", "chat.model", repo, map[string]any{"session": id, "model": cutAudit(cmd.Model)}, err)
	case proto.ChatEffort:
		d.record("user", "chat.effort", repo, map[string]any{"session": id, "effort": cutAudit(cmd.Effort)}, err)
	case proto.ChatUltracode:
		d.record("user", "chat.ultracode", repo, map[string]any{"session": id, "on": cmd.On}, err)
	case proto.ChatMCPToggle, proto.ChatMCPReconnect, proto.ChatMCPAuth, proto.ChatMCPCallback,
		proto.ChatMCPApprove, proto.ChatMCPRemove:
		// Never the URL of a sign-in: it carries the code.
		d.record("user", "chat.mcp", repo, map[string]any{"session": id, "op": cmd.Op, "server": cutAudit(cmd.Server), "on": cmd.On}, err)
	case proto.ChatMCPAddOp:
		// Never the command, the URL, the environment or the headers.
		f := map[string]any{"session": id, "op": cmd.Op}
		if cmd.MCP != nil {
			f["server"], f["scope"], f["transport"] = cutAudit(cmd.MCP.Name), cutAudit(cmd.MCP.Scope), cutAudit(cmd.MCP.Transport)
		}
		d.record("user", "chat.mcp", repo, f, err)
	case proto.ChatElicit:
		d.record("user", "chat.elicit", repo, map[string]any{"session": id, "request": cutAudit(cmd.Request), "action": cutAudit(cmd.Action)}, err)
	case proto.ChatPluginInstall:
		d.record("user", "chat.plugin", repo, map[string]any{"session": id, "plugin": cutAudit(cmd.Plugin)}, err)
	case proto.ChatBtw:
		// Never the text of the question.
		d.record("user", "chat.btw", repo, map[string]any{"session": id}, err)
	case proto.ChatSend:
		if len(cmd.Files) > 0 {
			size, types := 0, []string{}
			for _, f := range cmd.Files {
				size += len(f.Data)
				t := f.MediaType
				if !chatTypes[t] {
					t = "other"
				}
				if !slices.Contains(types, t) {
					types = append(types, t)
				}
			}
			slices.Sort(types)
			d.record("user", "chat.send", repo, map[string]any{"session": id, "files": len(cmd.Files), "bytes": size, "types": types}, err)
		}
	}
	return err
}

// chatModes, chatEfforts and chatTypes are the values that the guest
// takes (ADR-011). chatModel is the form of a model value.
var (
	chatModes   = []string{"default", "acceptEdits", "plan", "auto"}
	chatEfforts = []string{"low", "medium", "high", "xhigh", "max"}
	chatTypes   = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true,
		"image/webp": true, "application/pdf": true, "text/plain": true}
	chatModel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:\[\]-]{0,99}$`)
)

// checkChatCmd refuses a mode, an effort or a model that the guest does
// not take, before the value reaches the guest or the audit log.
func checkChatCmd(cmd proto.ChatCmd) error {
	switch cmd.Op {
	case proto.ChatMode:
		if !slices.Contains(chatModes, cmd.Mode) {
			return fmt.Errorf("%w: unknown mode", ErrChat)
		}
	case proto.ChatEffort:
		if !slices.Contains(chatEfforts, cmd.Effort) {
			return fmt.Errorf("%w: unknown effort level", ErrChat)
		}
	case proto.ChatModel:
		if !chatModel.MatchString(cmd.Model) {
			return fmt.Errorf("%w: unknown model", ErrChat)
		}
	}
	return nil
}

// cutAudit cuts a value of the browser to 100 bytes for the audit log.
func cutAudit(s string) string {
	if len(s) <= 100 {
		return s
	}
	s = s[:100]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

// ChatState returns the state of a chat session: the mode, the model, the
// effort, Ultracode and the model list.
func (d *Daemon) ChatState(ctx context.Context, repo string, id uint32) (proto.ChatState, error) {
	c, err := d.guest(repo)
	if err != nil {
		return proto.ChatState{}, err
	}
	var st proto.ChatState
	if err := c.Call(ctx, proto.MChatState, proto.SessionRef{ID: id}, &st); err != nil {
		return proto.ChatState{}, fmt.Errorf("%w: %w", ErrChat, err)
	}
	if st.Models == nil {
		st.Models = []proto.ChatModelInfo{}
	}
	return st, nil
}

// ChatHistory lists the past chats of Claude in the session directory of
// the repo, newest first.
func (d *Daemon) ChatHistory(ctx context.Context, repo string) ([]proto.ChatPast, error) {
	c, err := d.guest(repo)
	if err != nil {
		return nil, err
	}
	r, _ := d.reg.Get(repo)
	var list []proto.ChatPast
	if err := c.Call(ctx, proto.MChatHistory, proto.ChatHistoryReq{Dir: d.sessionDir(r)}, &list); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrChat, err)
	}
	if list == nil {
		list = []proto.ChatPast{}
	}
	return list, nil
}

// Resize sets the terminal size of a session.
func (d *Daemon) Resize(ctx context.Context, repo string, id uint32, cols, rows uint16) error {
	if _, ok := d.loginRunOf(repo, id); ok {
		// A login run keeps its width: see loginCols.
		return nil
	}
	c, err := d.guest(repo)
	if err != nil {
		return err
	}
	return c.Call(ctx, proto.MSessionResize, proto.SessionResize{ID: id, Cols: cols, Rows: rows}, nil)
}

// resync fills the buffers again after a guest connects: the guest holds
// the output of each session back until the daemon asks for the replay.
func (d *Daemon) resync(repo string, c *guestclient.Client) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	before := d.termIDs(repo)
	var list []proto.SessionInfo
	if err := c.Call(ctx, proto.MSessionList, nil, &list); err != nil {
		d.log.Warn("session list after connect", "repo", repo, "err", err)
		return
	}
	live := map[uint32]bool{}
	for _, s := range list {
		b := d.term(repo, s.ID, true)
		if b == nil {
			continue
		}
		live[s.ID] = true
		b.reset()
		// The guest sends the replay as output frames before the answer.
		if err := c.Call(ctx, proto.MSessionReplay, proto.SessionRef{ID: s.ID}, nil); err != nil {
			d.log.Warn("session replay", "repo", repo, "session", s.ID, "err", err)
			return
		}
		if !s.Running {
			b.exit(s.ExitCode)
		}
	}
	d.dropTerms(repo, func(id uint32) bool { return before[id] && !live[id] })
	d.changed(TopicSessions + "/" + repo)
	d.endStrayRuns(ctx, repo, c, list)
}
