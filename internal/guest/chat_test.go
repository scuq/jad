package guest

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/scuq/aditor/internal/proto"
)

// The fixture is the output of claude -p in the spike of F038 (docs/spikes.md):
// one allowed Write, one denied Write after two mode changes, and one
// interrupted turn.
func spikeOutput(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/chat-spike.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type nopWriter struct{ bytes.Buffer }

func (*nopWriter) Close() error { return nil }

func TestChatNotesPermissionRequests(t *testing.T) {
	b := spikeOutput(t)
	for _, size := range []int{1, 7, 4096, len(b)} {
		c := newChat(&nopWriter{})
		for off := 0; off < len(b); off += size {
			c.output(b[off:min(off+size, len(b))])
		}
		if len(c.pending) != 2 {
			t.Fatalf("chunks of %d: %d open requests, want 2", size, len(c.pending))
		}
		in := c.pending["8e602289-0771-4a87-a240-5ff14d99ece0"]
		var got map[string]string
		if err := json.Unmarshal(in, &got); err != nil || got["content"] != "hi" || !strings.HasSuffix(got["file_path"], "/hello.txt") {
			t.Fatalf("chunks of %d: input %s", size, in)
		}
	}
}

func TestChatCancelClosesRequest(t *testing.T) {
	c := newChat(&nopWriter{})
	c.output([]byte(`{"type":"control_request","request_id":"r1","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"ls"}}}` + "\n"))
	c.output([]byte(`{"type":"control_request","request_id":"r2","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{}}}` + "\n"))
	c.output([]byte(`{"type":"control_cancel_request","request_id":"r1"}` + "\n"))
	if _, ok := c.pending["r1"]; ok || len(c.pending) != 1 {
		t.Fatalf("open requests %v, want only r2", c.pending)
	}
	if _, err := c.inputLine(proto.ChatCmd{Op: proto.ChatPerm, Request: "r1", Allow: true}); !errors.Is(err, ErrChatRequest) {
		t.Fatalf("allow of a cancelled request: %v", err)
	}
}

func TestChatLongLineIsSkipped(t *testing.T) {
	c := newChat(&nopWriter{})
	req := `{"type":"control_request","request_id":"r1","request":{"subtype":"can_use_tool","input":{"x":"` + strings.Repeat("a", chatLineMax) + `"}}}` + "\n"
	c.output([]byte(req))
	c.output([]byte(`{"type":"control_request","request_id":"r2","request":{"subtype":"can_use_tool","input":{}}}` + "\n"))
	if _, ok := c.pending["r1"]; ok || len(c.pending) != 1 {
		t.Fatalf("pending %v", c.pending)
	}
}

func jsonEqual(t *testing.T, got []byte, want string) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(got, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

// The wanted lines are the ones that claude accepted in the spike.
func TestChatInputLines(t *testing.T) {
	c := newChat(&nopWriter{})
	c.output(spikeOutput(t))

	l, err := c.inputLine(proto.ChatCmd{Op: proto.ChatSend, Text: "Say ok."})
	if err != nil {
		t.Fatal(err)
	}
	jsonEqual(t, l, `{"type":"user","message":{"role":"user","content":"Say ok."}}`)

	l, err = c.inputLine(proto.ChatCmd{Op: proto.ChatPerm, Request: "8e602289-0771-4a87-a240-5ff14d99ece0", Allow: true})
	if err != nil {
		t.Fatal(err)
	}
	jsonEqual(t, l, `{"type":"control_response","response":{"subtype":"success","request_id":"8e602289-0771-4a87-a240-5ff14d99ece0","response":{"behavior":"allow","updatedInput":{"file_path":"/tmp/tmpnxv5c7qp/hello.txt","content":"hi"}}}}`)
	if _, err := c.inputLine(proto.ChatCmd{Op: proto.ChatPerm, Request: "8e602289-0771-4a87-a240-5ff14d99ece0", Allow: true}); !errors.Is(err, ErrChatRequest) {
		t.Fatalf("second answer: %v", err)
	}

	l, err = c.inputLine(proto.ChatCmd{Op: proto.ChatPerm, Request: "8b15013f-0329-4677-ab49-eadf1e2a79e3"})
	if err != nil {
		t.Fatal(err)
	}
	jsonEqual(t, l, `{"type":"control_response","response":{"subtype":"success","request_id":"8b15013f-0329-4677-ab49-eadf1e2a79e3","response":{"behavior":"deny","message":"The user declined."}}}`)

	l, _ = c.inputLine(proto.ChatCmd{Op: proto.ChatInterrupt})
	jsonEqual(t, l, `{"type":"control_request","request_id":"aditor-1","request":{"subtype":"interrupt"}}`)
	l, _ = c.inputLine(proto.ChatCmd{Op: proto.ChatMode, Mode: "plan"})
	jsonEqual(t, l, `{"type":"control_request","request_id":"aditor-2","request":{"subtype":"set_permission_mode","mode":"plan"}}`)

	for _, bad := range []proto.ChatCmd{
		{Op: proto.ChatSend},
		{Op: proto.ChatSend, Text: strings.Repeat("x", chatTextMax+1)},
		{Op: proto.ChatMode, Mode: "bypassPermissions"},
		{Op: proto.ChatPerm, Request: "made-up", Allow: true},
		{Op: "raw", Text: `{"type":"control_request"}`},
	} {
		if _, err := c.inputLine(bad); err == nil {
			t.Errorf("%+v: no error", bad)
		}
	}
}

// A chat session runs on pipes with the chat flags, takes commands, and
// ignores raw terminal input.
func TestChatSession(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "claude")
	// Prints its arguments, then echoes stdin.
	if err := os.WriteFile(fake, []byte("#!/bin/sh\necho \"ARGS $*\"\nexec cat\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	s := New(Config{})
	info, err := s.startSession(proto.SessionStart{Kind: KindChat, Argv: []string{fake, "--model", "m"}})
	if err != nil {
		t.Fatal(err)
	}
	ss := s.session(info.ID)
	defer func() { _ = ss.signal(9) }()
	if got := strings.Join(info.Argv[1:], " "); got != strings.Join(chatFlags, " ")+" --model m" {
		t.Fatalf("argv %q", got)
	}
	ss.write([]byte("raw\n"))
	if err := ss.chatCmd(proto.ChatCmd{Op: proto.ChatSend, Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	want := `{"message":{"content":"hello","role":"user"},"type":"user"}`
	deadline := time.Now().Add(5 * time.Second)
	for {
		ss.mu.Lock()
		ring := string(ss.ring)
		ss.mu.Unlock()
		if strings.Contains(ring, want) {
			if strings.Contains(ring, "raw") {
				t.Fatalf("raw input reached the chat: %q", ring)
			}
			if !strings.HasPrefix(ring, "ARGS -p --input-format stream-json") {
				t.Fatalf("output %q", ring)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("output %q", ring)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := ss.resize(100, 30); err != nil {
		t.Fatal(err)
	}

	term, err := s.startSession(proto.SessionStart{Kind: "shell", Argv: []string{"/bin/sh"}})
	if err != nil {
		t.Fatal(err)
	}
	ts := s.session(term.ID)
	defer func() { _ = ts.signal(9) }()
	if err := ts.chatCmd(proto.ChatCmd{Op: proto.ChatSend, Text: "x"}); err == nil {
		t.Fatal("a terminal took a chat command")
	}
}
