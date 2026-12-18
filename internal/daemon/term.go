package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/scuq/aditor/internal/guestclient"
	"github.com/scuq/aditor/internal/proto"
	"github.com/scuq/aditor/internal/registry"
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
	err = c.Call(ctx, proto.MChatCmd, cmd, nil)
	if err != nil {
		err = fmt.Errorf("%w: %w", ErrChat, err)
	}
	switch cmd.Op {
	case proto.ChatPerm:
		d.record("user", "chat.perm", repo, map[string]any{"session": id, "request": cmd.Request, "allow": cmd.Allow}, err)
	case proto.ChatMode:
		d.record("user", "chat.mode", repo, map[string]any{"session": id, "mode": cmd.Mode}, err)
	}
	return err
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
