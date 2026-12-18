package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/scuq/aditor/internal/guestclient"
	"github.com/scuq/aditor/internal/proto"
)

// ErrLSP reports a language server that cannot start, for example because
// the image has no server for the language.
var ErrLSP = errors.New("language server")

// lspBuffer is the number of messages of a server that wait for a slow
// page. A full buffer ends the server, because a lost message breaks the
// protocol.
const lspBuffer = 1024

type lspKey struct {
	repo string
	id   uint32
}

// LSPConn is one language server of a page.
type LSPConn struct {
	d      *Daemon
	key    lspKey
	client *guestclient.Client
	mu     sync.Mutex // ch and closed: an event can arrive while the page closes
	ch     chan []byte
	closed bool
}

// StartLSP starts the server of a language in the container of the repo.
func (d *Daemon) StartLSP(ctx context.Context, repo, lang string) (*LSPConn, error) {
	c, err := d.guest(repo)
	if err != nil {
		return nil, err
	}
	var st proto.LspStarted
	err = c.Call(ctx, proto.MLspStart, proto.LspStart{Lang: lang}, &st)
	if re, ok := errors.AsType[*guestclient.RemoteError](err); ok {
		err = fmt.Errorf("%w: %s", ErrLSP, re.Msg)
	}
	d.record("user", "lsp.start", repo, map[string]any{"lang": lang, "command": st.Command}, err)
	if err != nil {
		return nil, err
	}
	l := &LSPConn{d: d, key: lspKey{repo, st.ID}, client: c, ch: make(chan []byte, lspBuffer)}
	d.lmu.Lock()
	d.lsps[l.key] = l
	d.lmu.Unlock()
	return l, nil
}

// Recv returns the messages of the server. The channel closes when the
// server ends.
func (l *LSPConn) Recv() <-chan []byte { return l.ch }

// Send passes one message to the server.
func (l *LSPConn) Send(ctx context.Context, msg []byte) error {
	if len(msg) > proto.MaxLspMsg || !json.Valid(msg) {
		return fmt.Errorf("%w: the message is not JSON or larger than %d bytes", ErrLSP, proto.MaxLspMsg)
	}
	return l.client.Call(ctx, proto.MLspSend, proto.LspMsg{ID: l.key.id, Data: msg}, nil)
}

// Close stops the server.
func (l *LSPConn) Close() {
	l.end()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = l.client.Call(ctx, proto.MLspStop, proto.LspID{ID: l.key.id}, nil)
}

// end closes the channel once and forgets the server.
func (l *LSPConn) end() {
	l.d.lmu.Lock()
	delete(l.d.lsps, l.key)
	l.d.lmu.Unlock()
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closed {
		l.closed = true
		close(l.ch)
	}
}

// deliver passes a message to the page. It reports false if the buffer is
// full.
func (l *LSPConn) deliver(msg []byte) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return true
	}
	select {
	case l.ch <- msg:
		return true
	default:
		return false
	}
}

// lspEvent passes a message of a guest to its page, or ends the server.
func (d *Daemon) lspEvent(repo string, ev proto.Event) {
	switch ev.Topic {
	case proto.TopicLspMsg:
		var m proto.LspMsg
		if json.Unmarshal(ev.Data, &m) != nil {
			return
		}
		d.lmu.Lock()
		l := d.lsps[lspKey{repo, m.ID}]
		d.lmu.Unlock()
		if l == nil {
			return
		}
		if !l.deliver(m.Data) {
			d.log.Warn("language server too fast for the page", "repo", repo, "server", m.ID)
			go l.Close()
		}
	case proto.TopicLspExit:
		var x proto.LspExit
		if json.Unmarshal(ev.Data, &x) != nil {
			return
		}
		d.lmu.Lock()
		l := d.lsps[lspKey{repo, x.ID}]
		d.lmu.Unlock()
		if l != nil {
			l.end()
		}
	}
}

// dropLSP ends the servers of a repo whose guest is gone: those of the
// connection c, or all if c is nil.
func (d *Daemon) dropLSP(repo string, c *guestclient.Client) {
	d.lmu.Lock()
	var list []*LSPConn
	for k, l := range d.lsps {
		if k.repo == repo && (c == nil || l.client == c) {
			list = append(list, l)
		}
	}
	d.lmu.Unlock()
	for _, l := range list {
		l.end()
	}
}
