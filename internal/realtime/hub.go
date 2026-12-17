// Package realtime sends snapshots of topics to the browser, over one
// WebSocket for each tab.
//
// The browser subscribes to topics. After a change, the hub sends the whole
// new state of each changed topic, never a difference, so a lost message
// cannot leave the browser in a wrong state.
package realtime

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Version is the version of the envelope.
const Version = 1

const (
	queueSize       = 64 // envelopes for one browser; a full queue closes its socket
	maxTopics       = 64 // subscriptions of one socket
	maxTopicLen     = 128
	readLimit       = 4096
	pingInterval    = 30 * time.Second
	writeTimeout    = 10 * time.Second
	snapshotTimeout = 10 * time.Second
)

// Coalesce is the wait after a change before the hub sends. More changes in
// that time give one snapshot.
const Coalesce = 150 * time.Millisecond

// Envelope is one message to the browser. Seq grows with each snapshot that
// the hub starts. The browser drops a snapshot with a lower Seq than the
// last one of the same topic.
type Envelope struct {
	V     int    `json:"v"`
	Type  string `json:"type"` // snapshot or error
	Topic string `json:"topic,omitempty"`
	Seq   uint64 `json:"seq"`
	Data  any    `json:"data,omitempty"`
}

// SnapshotFunc returns the state of a topic.
type SnapshotFunc func(ctx context.Context, topic string) (any, error)

var errBadSub = errors.New("the topic is empty or too long, or the socket has 64 topics")

// Hub knows the sockets and their topics.
type Hub struct {
	snap SnapshotFunc
	log  *slog.Logger
	kick chan struct{}

	mu      sync.Mutex
	clients map[*client]struct{}
	dirty   map[string]struct{} // changed prefixes
	seq     uint64
}

type client struct {
	out    chan Envelope
	cancel context.CancelFunc
	topics map[string]struct{} // under Hub.mu
}

// New returns a hub. Run must run for changes to go out.
func New(snap SnapshotFunc, log *slog.Logger) *Hub {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Hub{
		snap: snap, log: log, kick: make(chan struct{}, 1),
		clients: map[*client]struct{}{}, dirty: map[string]struct{}{},
	}
}

// Changed marks each topic that is prefix, or starts with prefix and then
// "/" or ".", as changed.
func (h *Hub) Changed(prefix string) {
	h.mu.Lock()
	h.dirty[prefix] = struct{}{}
	h.mu.Unlock()
	select {
	case h.kick <- struct{}{}:
	default:
	}
}

// Run sends the snapshots of the changed topics until ctx ends.
func (h *Hub) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.kick:
		}
		t := time.NewTimer(Coalesce)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
		h.flush(ctx)
	}
}

func matches(topic, prefix string) bool {
	if !strings.HasPrefix(topic, prefix) {
		return false
	}
	if len(topic) == len(prefix) {
		return true
	}
	c := topic[len(prefix)]
	return c == '/' || c == '.'
}

func (h *Hub) flush(ctx context.Context) {
	h.mu.Lock()
	dirty := h.dirty
	h.dirty = map[string]struct{}{}
	topics := map[string]struct{}{}
	for c := range h.clients {
		for t := range c.topics {
			for p := range dirty {
				if matches(t, p) {
					topics[t] = struct{}{}
					break
				}
			}
		}
	}
	h.mu.Unlock()
	for t := range topics {
		seq := h.nextSeq()
		data, err := h.snapshot(ctx, t)
		e := envelope(t, seq, data, err)
		h.mu.Lock()
		for c := range h.clients {
			if _, ok := c.topics[t]; ok {
				h.sendLocked(c, e)
			}
		}
		h.mu.Unlock()
	}
}

func (h *Hub) nextSeq() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seq++
	return h.seq
}

func (h *Hub) snapshot(ctx context.Context, topic string) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, snapshotTimeout)
	defer cancel()
	return h.snap(ctx, topic)
}

func envelope(topic string, seq uint64, data any, err error) Envelope {
	if err != nil {
		return Envelope{V: Version, Type: "error", Topic: topic, Seq: seq, Data: map[string]string{"error": err.Error()}}
	}
	return Envelope{V: Version, Type: "snapshot", Topic: topic, Seq: seq, Data: data}
}

// sendLocked queues e. A browser that does not read closes its socket, and
// gets new snapshots of all its topics when it connects again.
func (h *Hub) sendLocked(c *client, e Envelope) {
	select {
	case c.out <- e:
	default:
		h.log.Warn("the browser reads too slowly: closing its event socket")
		c.cancel()
	}
}

func (h *Hub) send(c *client, e Envelope) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sendLocked(c, e)
}

// Serve runs one socket until it or ctx ends. The browser sends
// {"type":"sub","topic":T} and {"type":"unsub","topic":T}. The caller
// closes conn.
func (h *Hub) Serve(ctx context.Context, conn *websocket.Conn) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c := &client{out: make(chan Envelope, queueSize), cancel: cancel, topics: map[string]struct{}{}}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
	}()
	conn.SetReadLimit(readLimit)
	go h.write(ctx, cancel, conn, c)
	go KeepAlive(ctx, cancel, conn)
	for {
		var m struct {
			Type  string `json:"type"`
			Topic string `json:"topic"`
		}
		if err := wsjson.Read(ctx, conn, &m); err != nil {
			return err
		}
		switch m.Type {
		case "sub":
			h.subscribe(ctx, c, m.Topic)
		case "unsub":
			h.mu.Lock()
			delete(c.topics, m.Topic)
			h.mu.Unlock()
		default:
			h.send(c, envelope(m.Topic, h.nextSeq(), nil, errors.New("unknown message type")))
		}
	}
}

func (h *Hub) subscribe(ctx context.Context, c *client, topic string) {
	h.mu.Lock()
	if topic == "" || len(topic) > maxTopicLen || len(c.topics) >= maxTopics {
		h.seq++
		h.sendLocked(c, envelope(topic, h.seq, nil, errBadSub))
		h.mu.Unlock()
		return
	}
	c.topics[topic] = struct{}{}
	h.seq++
	seq := h.seq
	h.mu.Unlock()

	data, err := h.snapshot(ctx, topic)
	h.mu.Lock()
	defer h.mu.Unlock()
	if err != nil {
		// A topic with no snapshot is not subscribed.
		delete(c.topics, topic)
	} else if _, ok := c.topics[topic]; !ok {
		return
	}
	h.sendLocked(c, envelope(topic, seq, data, err))
}

func (h *Hub) write(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn, c *client) {
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-c.out:
			wctx, wcancel := context.WithTimeout(ctx, writeTimeout)
			err := wsjson.Write(wctx, conn, e)
			wcancel()
			if err != nil {
				return
			}
		}
	}
}

// KeepAlive pings conn every 30 seconds and calls cancel if no pong comes
// back within 10 seconds. A reader must run on conn, because the reader
// handles the pong.
func KeepAlive(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn) {
	t := time.NewTicker(pingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pctx, pcancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Ping(pctx)
			pcancel()
			if err != nil {
				cancel()
				return
			}
		}
	}
}
