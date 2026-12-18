package web

import (
	"context"
	"net/http"

	"github.com/coder/websocket"

	"github.com/scuq/aditor/internal/proto"
)

// lsp relays one language server of a repo: each text message is one
// JSON-RPC message. GET /ws/lsp?repo=ID&lang=LANG. The socket closes when
// the server ends, and the server ends when the socket closes.
func (s *server) lsp(w http.ResponseWriter, r *http.Request) {
	c, ctx, cancel, ok := s.accept(w, r)
	if !ok {
		return
	}
	defer cancel()
	c.SetReadLimit(proto.MaxLspMsg)
	q := r.URL.Query()
	l, err := s.opt.Daemon.StartLSP(ctx, q.Get("repo"), q.Get("lang"))
	if err != nil {
		// A close reason holds at most 123 bytes.
		msg := err.Error()
		if len(msg) > 120 {
			msg = msg[:120]
		}
		_ = c.Close(websocket.StatusPolicyViolation, msg)
		return
	}
	defer l.Close()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		defer stop()
		for {
			typ, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			if typ != websocket.MessageText {
				continue
			}
			if err := l.Send(ctx, data); err != nil {
				s.opt.Log.Debug("lsp send", "err", err)
				return
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			_ = c.Close(websocket.StatusNormalClosure, "")
			return
		case msg, ok := <-l.Recv():
			if !ok {
				_ = c.Close(websocket.StatusNormalClosure, "the language server ended")
				return
			}
			if err := c.Write(ctx, websocket.MessageText, msg); err != nil {
				return
			}
		}
	}
}
