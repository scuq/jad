// Package guestclient is the daemon side of the protocol with a guest.
// Everything that a guest sends is untrusted input.
package guestclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/scuq/aditor/internal/proto"
)

// Handler gets what the guest sends without a call. The client calls it from
// its read goroutine, in the order of the frames.
type Handler interface {
	Term(session uint32, data []byte)
	Event(ev proto.Event)
}

// Client is one connection to a guest.
type Client struct {
	Hello proto.Hello

	conn net.Conn
	h    Handler
	wmu  sync.Mutex

	mu      sync.Mutex
	nextID  uint64
	pending map[uint64]chan proto.Resp
	err     error
	done    chan struct{}
}

// ErrClosed reports a call on a connection that ended.
var ErrClosed = errors.New("guest connection closed")

// New reads the Hello frame of the guest and returns the client. The caller
// must call Serve.
func New(conn net.Conn, h Handler) (*Client, error) {
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	t, payload, err := proto.Read(conn)
	_ = conn.SetReadDeadline(time.Time{})
	if err != nil {
		return nil, fmt.Errorf("guest hello: %w", err)
	}
	c := &Client{conn: conn, h: h, pending: map[uint64]chan proto.Resp{}, done: make(chan struct{})}
	if t != proto.THello || json.Unmarshal(payload, &c.Hello) != nil {
		return nil, errors.New("guest hello: not a hello frame")
	}
	return c, nil
}

// Serve reads frames until the connection ends, and returns the cause.
func (c *Client) Serve() error {
	var err error
	for err == nil {
		var t proto.Type
		var payload []byte
		if t, payload, err = proto.Read(c.conn); err != nil {
			break
		}
		switch t {
		case proto.TTerm:
			var id uint32
			var data []byte
			if id, data, err = proto.SplitTerm(payload); err == nil {
				c.h.Term(id, data)
			}
		case proto.TEvent:
			var ev proto.Event
			if err = json.Unmarshal(payload, &ev); err == nil {
				c.h.Event(ev)
			}
		case proto.TResp:
			var resp proto.Resp
			if err = json.Unmarshal(payload, &resp); err == nil {
				c.mu.Lock()
				ch := c.pending[resp.ID]
				delete(c.pending, resp.ID)
				c.mu.Unlock()
				if ch != nil {
					ch <- resp
				}
			}
		default:
			err = fmt.Errorf("guest sent frame type %d", t)
		}
	}
	_ = c.conn.Close()
	c.mu.Lock()
	c.err = err
	close(c.done)
	c.mu.Unlock()
	return err
}

// Close ends the connection.
func (c *Client) Close() { _ = c.conn.Close() }

// Done is closed when the connection ended.
func (c *Client) Done() <-chan struct{} { return c.done }

// RemoteError is an error that the guest reported for a call, as opposed
// to a failure of the connection.
type RemoteError struct{ Msg string }

func (e *RemoteError) Error() string { return e.Msg }

// Call does one call. If out is not nil, Call decodes the result into it.
func (c *Client) Call(ctx context.Context, method string, params, out any) error {
	req := proto.Req{Method: method}
	if params != nil {
		raw, err := json.Marshal(params)
		if err != nil {
			return err
		}
		req.Params = raw
	}
	ch := make(chan proto.Resp, 1)
	c.mu.Lock()
	c.nextID++
	req.ID = c.nextID
	c.pending[req.ID] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, req.ID)
		c.mu.Unlock()
	}()

	c.wmu.Lock()
	err := proto.WriteJSON(c.conn, proto.TReq, req)
	c.wmu.Unlock()
	if err != nil {
		return err
	}
	select {
	case resp := <-ch:
		if resp.Error != "" {
			return &RemoteError{Msg: resp.Error}
		}
		if out != nil {
			return json.Unmarshal(resp.Result, out)
		}
		return nil
	case <-c.done:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Input sends terminal input to a session.
func (c *Client) Input(session uint32, data []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	return proto.Write(c.conn, proto.TTerm, proto.Term(session, data))
}
