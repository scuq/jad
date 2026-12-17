package web

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/scuq/aditor/internal/daemon"
	"github.com/scuq/aditor/internal/realtime"
)

// The terminal socket carries all terminals of one tab. Each terminal has
// a channel number that the browser chooses.
//
//   - Browser to server, text: {"op":"attach","ch":N,"repo":ID,"session":S,"cols":C,"rows":R},
//     {"op":"detach","ch":N}, {"op":"resize","ch":N,"cols":C,"rows":R}.
//   - Browser to server, binary: 4-byte big-endian channel, then keyboard input.
//   - Server to browser, text: attached, reset (clear the terminal, the
//     buffer follows), exit (with code), error.
//   - Server to browser, binary: 4-byte big-endian channel, then output.
//
// Flow control: a browser that reads too slowly falls behind the daemon
// buffer. Its channel then gets reset and the whole buffer again, so the
// daemon holds a bounded amount of memory for it.
const (
	maxChannels   = 32
	termReadLimit = 64<<10 + 4
	termTimeout   = 10 * time.Second
	termChunk     = 64 << 10
)

type termMsg struct {
	Op      string `json:"op"`
	Ch      uint32 `json:"ch"`
	Repo    string `json:"repo,omitempty"`
	Session uint32 `json:"session,omitempty"`
	Cols    uint16 `json:"cols,omitempty"`
	Rows    uint16 `json:"rows,omitempty"`
	Code    *int   `json:"code,omitempty"`
	Error   string `json:"error,omitempty"`
}

type termChan struct {
	repo    string
	session uint32
	cancel  context.CancelFunc
}

type termConn struct {
	d      *daemon.Daemon
	c      *websocket.Conn
	ctx    context.Context
	cancel context.CancelFunc

	mu    sync.Mutex
	chans map[uint32]*termChan
}

var errFrame = errors.New("a binary frame is shorter than its channel number")

func (s *server) term(w http.ResponseWriter, r *http.Request) {
	c, ctx, cancel, ok := s.accept(w, r)
	if !ok {
		return
	}
	defer cancel()
	c.SetReadLimit(termReadLimit)
	t := &termConn{d: s.opt.Daemon, c: c, ctx: ctx, cancel: cancel, chans: map[uint32]*termChan{}}
	go realtime.KeepAlive(ctx, cancel, c)
	err := t.read()
	cancel()
	if errors.Is(err, errFrame) {
		_ = c.Close(websocket.StatusPolicyViolation, err.Error())
		return
	}
	_ = c.Close(websocket.StatusNormalClosure, "")
}

func (t *termConn) read() error {
	for {
		typ, data, err := t.c.Read(t.ctx)
		if err != nil {
			return err
		}
		if typ == websocket.MessageBinary {
			if len(data) < 4 {
				return errFrame
			}
			ch := binary.BigEndian.Uint32(data)
			tc := t.get(ch)
			if tc == nil {
				t.fail(ch, "no such channel")
				continue
			}
			if err := t.d.Input(tc.repo, tc.session, data[4:]); err != nil {
				t.fail(ch, err.Error())
			}
			continue
		}
		var m termMsg
		if err := json.Unmarshal(data, &m); err != nil {
			t.fail(0, "the message is not valid JSON")
			continue
		}
		switch m.Op {
		case "attach":
			t.attach(m)
		case "detach":
			t.mu.Lock()
			if tc := t.chans[m.Ch]; tc != nil {
				tc.cancel()
				delete(t.chans, m.Ch)
			}
			t.mu.Unlock()
		case "resize":
			if tc := t.get(m.Ch); tc != nil {
				t.resize(m.Ch, tc, m.Cols, m.Rows)
			} else {
				t.fail(m.Ch, "no such channel")
			}
		default:
			t.fail(m.Ch, "unknown op")
		}
	}
}

func (t *termConn) get(ch uint32) *termChan {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.chans[ch]
}

func (t *termConn) attach(m termMsg) {
	if m.Ch == 0 {
		t.fail(0, "channel 0 is not valid")
		return
	}
	t.mu.Lock()
	if _, dup := t.chans[m.Ch]; dup || len(t.chans) >= maxChannels {
		t.mu.Unlock()
		t.fail(m.Ch, "the channel is in use, or the socket has 32 channels")
		return
	}
	ctx, cancel := context.WithCancel(t.ctx)
	tc := &termChan{repo: m.Repo, session: m.Session, cancel: cancel}
	t.chans[m.Ch] = tc
	t.mu.Unlock()
	if m.Cols > 0 && m.Rows > 0 {
		t.resize(m.Ch, tc, m.Cols, m.Rows)
	}
	go t.stream(ctx, m.Ch, tc)
}

func (t *termConn) resize(ch uint32, tc *termChan, cols, rows uint16) {
	ctx, cancel := context.WithTimeout(t.ctx, 5*time.Second)
	defer cancel()
	if err := t.d.Resize(ctx, tc.repo, tc.session, cols, rows); err != nil {
		t.fail(ch, err.Error())
	}
}

// stream sends the buffer and then the output of one session, and attaches
// again after a resync.
func (t *termConn) stream(ctx context.Context, ch uint32, tc *termChan) {
	defer func() {
		tc.cancel()
		t.mu.Lock()
		if t.chans[ch] == tc {
			delete(t.chans, ch)
		}
		t.mu.Unlock()
	}()
	op := "attached"
	for {
		st, sub, err := t.d.Attach(tc.repo, tc.session)
		if err != nil {
			t.fail(ch, err.Error())
			return
		}
		if t.text(termMsg{Op: op, Ch: ch}) != nil || t.binary(ch, st.Snapshot) != nil {
			if sub != nil {
				sub.Close()
			}
			return
		}
		op = "reset"
		if sub == nil {
			code := st.ExitCode
			_ = t.text(termMsg{Op: "exit", Ch: ch, Code: &code})
			return
		}
		if !t.follow(ctx, ch, sub) {
			return
		}
	}
}

// follow sends the output of sub until it ends. It reports true if the
// channel must attach again.
func (t *termConn) follow(ctx context.Context, ch uint32, sub *daemon.TermSub) bool {
	defer sub.Close()
	for {
		select {
		case <-ctx.Done():
			return false
		case data, ok := <-sub.C:
			if !ok {
				reason, code := sub.Reason()
				switch reason {
				case daemon.EndResync:
					return true
				case daemon.EndExit:
					_ = t.text(termMsg{Op: "exit", Ch: ch, Code: &code})
				default:
					t.fail(ch, "the session or its container is gone")
				}
				return false
			}
			if t.binary(ch, data) != nil {
				return false
			}
		}
	}
}

func (t *termConn) fail(ch uint32, text string) {
	_ = t.text(termMsg{Op: "error", Ch: ch, Error: text})
}

// write sends one message. A write that takes longer than termTimeout ends
// the socket.
func (t *termConn) write(typ websocket.MessageType, p []byte) error {
	ctx, cancel := context.WithTimeout(t.ctx, termTimeout)
	defer cancel()
	err := t.c.Write(ctx, typ, p)
	if err != nil {
		t.cancel()
	}
	return err
}

func (t *termConn) text(m termMsg) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return t.write(websocket.MessageText, b)
}

func (t *termConn) binary(ch uint32, data []byte) error {
	for len(data) > 0 {
		n := min(len(data), termChunk)
		frame := make([]byte, 4+n)
		binary.BigEndian.PutUint32(frame, ch)
		copy(frame[4:], data[:n])
		if err := t.write(websocket.MessageBinary, frame); err != nil {
			return err
		}
		data = data[n:]
	}
	return nil
}
