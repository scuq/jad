package realtime

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestMatches(t *testing.T) {
	for _, c := range []struct {
		topic, prefix string
		want          bool
	}{
		{"repos", "repos", true},
		{"egress.rules/abc", "egress", true},
		{"egress.requests", "egress", true},
		{"sessions/abc", "sessions/abc", true},
		{"sessions/abcd", "sessions/abc", false},
		{"reposx", "repos", false},
	} {
		if got := matches(c.topic, c.prefix); got != c.want {
			t.Errorf("matches(%q, %q) = %v", c.topic, c.prefix, got)
		}
	}
}

func TestSubscribeAndChange(t *testing.T) {
	var n atomic.Int64
	h := New(func(_ context.Context, topic string) (any, error) {
		if topic != "repos" {
			return nil, errors.New("unknown topic")
		}
		return n.Add(1), nil
	}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go h.Run(ctx)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		_ = h.Serve(r.Context(), c)
	}))
	defer srv.Close()

	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	read := func() Envelope {
		t.Helper()
		rctx, rcancel := context.WithTimeout(ctx, 5*time.Second)
		defer rcancel()
		var e Envelope
		if err := wsjson.Read(rctx, c, &e); err != nil {
			t.Fatal(err)
		}
		return e
	}

	_ = wsjson.Write(ctx, c, map[string]string{"type": "sub", "topic": "repos"})
	first := read()
	if first.Type != "snapshot" || first.Topic != "repos" || first.Data != float64(1) {
		t.Fatalf("first snapshot %+v", first)
	}
	// Three changes in the coalesce time give one snapshot.
	h.Changed("repos")
	h.Changed("repos")
	h.Changed("repos")
	second := read()
	if second.Data != float64(2) || second.Seq <= first.Seq {
		t.Fatalf("second snapshot %+v after %+v", second, first)
	}

	_ = wsjson.Write(ctx, c, map[string]string{"type": "sub", "topic": "nothing"})
	if e := read(); e.Type != "error" || e.Topic != "nothing" {
		t.Fatalf("unknown topic gave %+v", e)
	}
	h.Changed("nothing")
	h.Changed("repos")
	if e := read(); e.Topic != "repos" || e.Data != float64(3) {
		t.Fatalf("after the error %+v", e)
	}
}
