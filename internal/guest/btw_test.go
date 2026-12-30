package guest

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/scuq/jad/internal/proto"
)

// TestBtw runs a side question against a fake claude: the question goes on
// stdin, the arguments fork the conversation with no tools, and two
// jad_btw lines come, running and then done.
func TestBtw(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "claude")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$0.args\"\ncat > \"$0.in\"\n" +
		`echo '{"type":"result","is_error":false,"result":"It is 4.","total_cost_usd":0.25}'` + "\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	c := newChat(&nopWriter{})
	lines := make(chan map[string]any, 4)
	c.inject = func(b []byte) {
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		lines <- m
	}
	c.setupMCP(dir, os.Environ(), fake, nil)

	if err := c.do(proto.ChatCmd{Op: proto.ChatBtw, Text: "2+2?"}); !errors.Is(err, ErrBtw) {
		t.Fatalf("before init: %v", err)
	}
	c.state.ClaudeID, c.state.Model = "abc", "sonnet"
	if err := c.do(proto.ChatCmd{Op: proto.ChatBtw, Text: "  "}); !errors.Is(err, ErrChatCmd) {
		t.Fatalf("empty: %v", err)
	}
	if err := c.do(proto.ChatCmd{Op: proto.ChatBtw, Text: " 2+2? "}); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	for len(got) < 2 {
		select {
		case m := <-lines:
			got = append(got, m)
		case <-time.After(10 * time.Second):
			t.Fatalf("lines: %v", got)
		}
	}
	if got[0]["state"] != "running" || got[0]["question"] != "2+2?" {
		t.Errorf("first line: %v", got[0])
	}
	if got[1]["state"] != "done" || got[1]["answer"] != "It is 4." || got[1]["cost_usd"] != 0.25 || got[1]["id"] != got[0]["id"] {
		t.Errorf("second line: %v", got[1])
	}
	in, _ := os.ReadFile(fake + ".in")
	if string(in) != "2+2?" {
		t.Errorf("stdin %q", in)
	}
	b, _ := os.ReadFile(fake + ".args")
	args := strings.Split(strings.TrimSpace(string(b)), "\n")
	for _, want := range []string{"--resume", "abc", "--fork-session", "--no-session-persistence", "--strict-mcp-config", "--model", "sonnet"} {
		if !slices.Contains(args, want) {
			t.Errorf("args %q have no %s", args, want)
		}
	}
	if i := slices.Index(args, "--tools"); i < 0 || args[i+1] != "" {
		t.Errorf("args %q do not turn the tools off", args)
	}
}

func TestParseBtw(t *testing.T) {
	if _, _, err := parseBtw([]byte(`{"type":"result","is_error":true,"result":"Prompt is too long"}`), nil, nil); err == nil || err.Error() != "Prompt is too long" {
		t.Errorf("error result: %v", err)
	}
	if _, _, err := parseBtw([]byte("No conversation found with session ID: x\n"), errors.New("exit status 1"), nil); err == nil || !strings.Contains(err.Error(), "No conversation") {
		t.Errorf("no result: %v", err)
	}
	if a, _, err := parseBtw([]byte("warning\n{\"type\":\"result\",\"result\":\"ok\"}\n"), nil, nil); err != nil || a != "ok" {
		t.Errorf("warning first: %q %v", a, err)
	}
}
