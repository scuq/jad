package guest

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/scuq/jad/internal/proto"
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
	jsonEqual(t, l, `{"type":"control_request","request_id":"jad-1","request":{"subtype":"interrupt"}}`)
	l, _ = c.inputLine(proto.ChatCmd{Op: proto.ChatMode, Mode: "plan"})
	jsonEqual(t, l, `{"type":"control_request","request_id":"jad-2","request":{"subtype":"set_permission_mode","mode":"plan"}}`)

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

// spike2 returns the lines of the fixture of the F039 spike (docs/spikes.md).
func spike2(t *testing.T) [][]byte {
	t.Helper()
	b, err := os.ReadFile("testdata/chat-spike2.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Split(bytes.TrimSuffix(b, []byte("\n")), []byte("\n"))
}

// ownLine returns a control_response line of the fixture with the request
// id of an own request of the guest.
func ownLine(t *testing.T, line []byte, id string) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(line, &m); err != nil {
		t.Fatal(err)
	}
	m["response"].(map[string]any)["request_id"] = id
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

// outLines splits filter output into lines and checks that it ends with a
// newline.
func outLines(t *testing.T, out []byte) []string {
	t.Helper()
	if len(out) == 0 {
		return nil
	}
	if out[len(out)-1] != '\n' {
		t.Fatalf("output without a newline at the end: %q", out)
	}
	return strings.Split(string(out[:len(out)-1]), "\n")
}

// initChat returns a chat that got the initialize and get_settings answers
// of the fixture.
func initChat(t *testing.T) (*chat, *nopWriter) {
	t.Helper()
	w := &nopWriter{}
	c := newChat(w)
	c.start()
	lines := spike2(t)
	if out := c.output(ownLine(t, lines[0], "jad-1")); len(out) != 0 {
		t.Fatalf("the initialize answer passed: %.200s", out)
	}
	return c, w
}

func TestChatStartLines(t *testing.T) {
	w := &nopWriter{}
	c := newChat(w)
	c.start()
	got := strings.Split(strings.TrimSuffix(w.String(), "\n"), "\n")
	if len(got) != 2 {
		t.Fatalf("start wrote %q", w.String())
	}
	jsonEqual(t, []byte(got[0]), `{"type":"control_request","request_id":"jad-1","request":{"subtype":"initialize"}}`)
	jsonEqual(t, []byte(got[1]), `{"type":"control_request","request_id":"jad-2","request":{"subtype":"get_settings"}}`)
}

func TestChatControlLines(t *testing.T) {
	c, _ := initChat(t)
	for _, tc := range []struct {
		cmd  proto.ChatCmd
		want string
	}{
		{proto.ChatCmd{Op: proto.ChatMode, Mode: "auto"}, `{"type":"control_request","request_id":"jad-3","request":{"subtype":"set_permission_mode","mode":"auto"}}`},
		{proto.ChatCmd{Op: proto.ChatModel, Model: "sonnet"}, `{"type":"control_request","request_id":"jad-4","request":{"subtype":"set_model","model":"sonnet"}}`},
		{proto.ChatCmd{Op: proto.ChatEffort, Effort: "xhigh"}, `{"type":"control_request","request_id":"jad-5","request":{"subtype":"apply_flag_settings","settings":{"effortLevel":"xhigh"}}}`},
		{proto.ChatCmd{Op: proto.ChatUltracode, On: true}, `{"type":"control_request","request_id":"jad-6","request":{"subtype":"apply_flag_settings","settings":{"ultracode":true}}}`},
		{proto.ChatCmd{Op: proto.ChatUltracode}, `{"type":"control_request","request_id":"jad-7","request":{"subtype":"apply_flag_settings","settings":{"ultracode":false}}}`},
	} {
		l, err := c.inputLine(tc.cmd)
		if err != nil {
			t.Fatalf("%+v: %v", tc.cmd, err)
		}
		jsonEqual(t, l, tc.want)
	}
}

func TestChatRefusals(t *testing.T) {
	c := newChat(&nopWriter{})
	if _, err := c.inputLine(proto.ChatCmd{Op: proto.ChatModel, Model: "sonnet"}); !errors.Is(err, ErrChatCmd) || !strings.Contains(err.Error(), "not known yet") {
		t.Fatalf("model before initialize: %v", err)
	}
	c, _ = initChat(t)
	for _, bad := range []proto.ChatCmd{
		{Op: proto.ChatMode, Mode: "bypassPermissions"},
		{Op: proto.ChatMode, Mode: "dontAsk"},
		{Op: proto.ChatMode},
		{Op: proto.ChatEffort, Effort: "auto"},
		{Op: proto.ChatEffort},
		{Op: proto.ChatModel, Model: "nonsense-model-x"},
		{Op: proto.ChatModel},
		{Op: proto.ChatModel, Model: strings.Repeat("a", 101)},
	} {
		if _, err := c.inputLine(bad); !errors.Is(err, ErrChatCmd) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	// Each open request of the guest counts, up to the limit.
	c = newChat(&nopWriter{})
	for i := range chatOwnMax {
		if _, err := c.inputLine(proto.ChatCmd{Op: proto.ChatInterrupt}); err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
	}
	if _, err := c.inputLine(proto.ChatCmd{Op: proto.ChatInterrupt}); err == nil || !strings.Contains(err.Error(), "too many open requests") {
		t.Fatalf("request over the limit: %v", err)
	}
}

func TestChatInitAndSettings(t *testing.T) {
	c, _ := initChat(t)
	st := c.stateCopy()
	if len(st.Models) == 0 || len(st.Models) > 13 || st.Mode != "default" {
		t.Fatalf("state after initialize: %+v", st)
	}
	if st.Version != "2.1.352" || st.Plan != "Claude Max" {
		t.Fatalf("version and plan after initialize: %q %q", st.Version, st.Plan)
	}
	for _, m := range st.Models {
		if m.Value == "claude-haiku-4-5-20251001" && (m.SupportsEffort || len(m.EffortLevels) != 0 || !m.Overflow) {
			t.Fatalf("haiku 4.5: %+v", m)
		}
		if m.Value == "default" && (m.ResolvedModel != "claude-opus-5-5" || len(m.EffortLevels) != 5 || !m.SupportsAutoMode) {
			t.Fatalf("default: %+v", m)
		}
	}
	if _, err := c.inputLine(proto.ChatCmd{Op: proto.ChatModel, Model: "sonnet"}); err != nil {
		t.Fatal(err)
	}

	out := outLines(t, c.output(ownLine(t, spike2(t)[1], "jad-2")))
	if len(out) != 1 {
		t.Fatalf("settings answer gave %q", out)
	}
	jsonEqual(t, []byte(out[0]), `{"type":"jad_state","mode":"default","model":"","model_id":"claude-haiku-5-5","effort":"medium","ultracode":false,"ultracode_available":true,"version":"2.1.352","plan":"Claude Max"}`)

	// The answer to set_model: the value and the resolved id.
	out = outLines(t, c.output(ownLine(t, spike2(t)[3], "jad-3")))
	jsonEqual(t, []byte(out[0]), `{"type":"jad_state","mode":"default","model":"sonnet","model_id":"claude-sonnet-5-5","effort":"medium","ultracode":false,"ultracode_available":true,"version":"2.1.352","plan":"Claude Max"}`)

	// The models of a copy are not the ones of the chat.
	st = c.stateCopy()
	st.Models[0].Value = "x"
	if c.stateCopy().Models[0].Value == "x" {
		t.Fatal("the state copy shares the models")
	}
}

func TestChatOwnErrorAndForeignResponse(t *testing.T) {
	c, _ := initChat(t)
	if _, err := c.inputLine(proto.ChatCmd{Op: proto.ChatModel, Model: "haiku"}); err != nil {
		t.Fatal(err)
	}
	lines := spike2(t)
	out := outLines(t, c.output(ownLine(t, lines[7], "jad-3")))
	if len(out) != 1 {
		t.Fatalf("error answer gave %q", out)
	}
	jsonEqual(t, []byte(out[0]), `{"type":"jad_error","op":"model","error":"Model 'nonsense-model-x' not found"}`)
	if st := c.stateCopy(); st.ModelID != "claude-haiku-4-5" {
		t.Fatalf("model id after the error: %q", st.ModelID)
	}
	if _, ok := c.own["jad-3"]; ok {
		t.Fatal("the answered request is still open")
	}
	// The answer of a request the guest did not write passes as it is.
	in := append(append([]byte{}, lines[3]...), '\n')
	if got := c.output(in); !bytes.Equal(got, in) {
		t.Fatalf("foreign answer: %q", got)
	}
}

func TestChatSendFiles(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nrest")
	pdf := []byte("%PDF-1.4 x")
	c := newChat(&nopWriter{})
	l, err := c.inputLine(proto.ChatCmd{Op: proto.ChatSend, Text: "look", Files: []proto.ChatFile{
		{Name: "a.png", MediaType: "image/png", Data: png},
		{Name: "s.pdf", MediaType: "application/pdf", Data: pdf},
		{Name: "n.txt", MediaType: "text/plain", Data: []byte("hi <there>")},
	}})
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString
	jsonEqual(t, l, `{"type":"user","message":{"role":"user","content":[
		{"type":"text","text":"look"},
		{"type":"image","source":{"type":"base64","media_type":"image/png","data":"`+b64(png)+`"}},
		{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":"`+b64(pdf)+`"},"title":"s.pdf"},
		{"type":"document","source":{"type":"text","media_type":"text/plain","data":"hi <there>"},"title":"n.txt"}]}}`)

	l, err = c.inputLine(proto.ChatCmd{Op: proto.ChatSend, Files: []proto.ChatFile{{Name: "a.png", MediaType: "image/png", Data: png}}})
	if err != nil {
		t.Fatal(err)
	}
	jsonEqual(t, l, `{"type":"user","message":{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"`+b64(png)+`"}}]}}`)

	file := func(name, mt string, data []byte) proto.ChatFile {
		return proto.ChatFile{Name: name, MediaType: mt, Data: data}
	}
	many := make([]proto.ChatFile, 9)
	for i := range many {
		many[i] = file("a.png", "image/png", png)
	}
	big := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, chatFilesBytes-8)...)
	for _, bad := range []proto.ChatCmd{
		{Op: proto.ChatSend},
		{Op: proto.ChatSend, Files: many},
		{Op: proto.ChatSend, Files: []proto.ChatFile{file("a.png", "image/png", big), file("b.txt", "text/plain", []byte("x"))}},
		{Op: proto.ChatSend, Files: []proto.ChatFile{file("a/b", "image/png", png)}},
		{Op: proto.ChatSend, Files: []proto.ChatFile{file("a\\b", "image/png", png)}},
		{Op: proto.ChatSend, Files: []proto.ChatFile{file("x\x01", "image/png", png)}},
		{Op: proto.ChatSend, Files: []proto.ChatFile{file("", "image/png", png)}},
		{Op: proto.ChatSend, Files: []proto.ChatFile{file("a", "image/png", nil)}},
		{Op: proto.ChatSend, Files: []proto.ChatFile{file("a.svg", "image/svg+xml", []byte("<svg/>"))}},
		{Op: proto.ChatSend, Files: []proto.ChatFile{file("a.png", "image/png", []byte{0xff, 0xd8, 0xff, 0})}},
		{Op: proto.ChatSend, Files: []proto.ChatFile{file("a.txt", "text/plain", []byte{0xff, 0xfe})}},
		{Op: proto.ChatSend, Files: []proto.ChatFile{file("a.txt", "text/plain", []byte("a\x00b"))}},
		{Op: proto.ChatSend, Files: []proto.ChatFile{file("a.pdf", "application/pdf", []byte("PDF"))}},
	} {
		if _, err := c.inputLine(bad); !errors.Is(err, ErrChatCmd) {
			t.Errorf("%d files, %v: %v", len(bad.Files), func() []string {
				var n []string
				for _, f := range bad.Files {
					n = append(n, f.Name+" "+f.MediaType)
				}
				return n
			}(), err)
		}
	}
	// 512 KiB in total pass.
	if _, err := c.inputLine(proto.ChatCmd{Op: proto.ChatSend, Files: []proto.ChatFile{file("a.png", "image/png", big)}}); err != nil {
		t.Fatal(err)
	}
}

func TestChatFilterLines(t *testing.T) {
	c := newChat(&nopWriter{})
	if out := c.output([]byte(`{"type":"assistant","message":`)); len(out) != 0 {
		t.Fatalf("a partial line passed: %q", out)
	}
	if out := c.output([]byte(`{"content":[]}}` + "\nstderr text\n")); string(out) != `{"type":"assistant","message":{"content":[]}}`+"\nstderr text\n" {
		t.Fatalf("output %q", out)
	}
	long := bytes.Repeat([]byte("a"), chatLineMax+10)
	out := outLines(t, c.output(append(long, '\n')))
	if len(out) != 1 {
		t.Fatalf("long line gave %q", out)
	}
	jsonEqual(t, []byte(out[0]), `{"type":"jad_skipped","bytes":`+strconv.Itoa(len(long))+`}`)

	// A sent image gets its name back in the replay.
	png := []byte("\x89PNG\r\n\x1a\nabcd")
	if err := c.do(proto.ChatCmd{Op: proto.ChatSend, Text: "x", Files: []proto.ChatFile{{Name: "red.png", MediaType: "image/png", Data: png}}}); err != nil {
		t.Fatal(err)
	}
	data := base64.StdEncoding.EncodeToString(png)
	out = outLines(t, c.output([]byte(`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"x"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"`+data+`"}}]},"isReplay":true}`+"\n")))
	jsonEqual(t, []byte(out[0]), `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"x"},{"type":"jad_attachment","kind":"image","name":"red.png","media_type":"image/png","size":`+strconv.Itoa(len(png))+`}]},"isReplay":true}`)
	if len(c.names) != 0 {
		t.Fatalf("names left: %v", c.names)
	}

	// A document keeps its title; an image in a tool result is stripped.
	out = outLines(t, c.output([]byte(`{"type":"user","message":{"content":[{"type":"document","source":{"type":"text","media_type":"text/plain","data":"abc"},"title":"n.txt"},{"type":"tool_result","tool_use_id":"t1","content":[{"type":"image","source":{"type":"base64","media_type":"image/gif","data":"R0lGODlh"}}]}]}}`+"\n")))
	jsonEqual(t, []byte(out[0]), `{"type":"user","message":{"content":[{"type":"jad_attachment","kind":"document","name":"n.txt","media_type":"text/plain","size":3},{"type":"tool_result","tool_use_id":"t1","content":[{"type":"jad_attachment","kind":"image","name":"","media_type":"image/gif","size":6}]}]}}`)

	// The rest of the output at its end gets a newline.
	c.output([]byte("partial"))
	if got := string(c.flush()); got != "partial\n" {
		t.Fatalf("flush %q", got)
	}
}

// The fixture passes the filter: replayed files lose their data, a result
// line gets a jad_state line, and the other lines pass as they are.
func TestChatFilterFixture(t *testing.T) {
	lines := spike2(t)
	c := newChat(&nopWriter{})
	var in []byte
	for _, l := range lines {
		in = append(append(in, l...), '\n')
	}
	var out []byte
	for off := 0; off < len(in); off += 5000 {
		out = append(out, c.output(in[off:min(off+5000, len(in))])...)
	}
	got := outLines(t, out)
	j := 0
	stripped, states := 0, 0
	for _, l := range lines {
		if j >= len(got) {
			t.Fatal("output ends early")
		}
		var h struct {
			Type     string `json:"type"`
			IsReplay bool   `json:"isReplay"`
		}
		_ = json.Unmarshal(l, &h)
		g := got[j]
		j++
		if h.Type == "user" && h.IsReplay && (bytes.Contains(l, []byte(`"type":"image"`)) || bytes.Contains(l, []byte(`"type":"document"`))) {
			if strings.Contains(g, `"data"`) || !strings.Contains(g, `"jad_attachment"`) {
				t.Fatalf("replay line kept its data: %.300s", g)
			}
			stripped++
		} else if g != string(l) {
			t.Fatalf("line changed:\n%.300s\n%.300s", l, g)
		}
		if h.Type == "result" {
			if !strings.HasPrefix(got[j], `{"type":"jad_state"`) {
				t.Fatalf("after a result: %.200s", got[j])
			}
			j++
			states++
		}
	}
	if j != len(got) || stripped != 4 || states != 17 {
		t.Fatalf("%d of %d lines, %d stripped, %d states", j, len(got), stripped, states)
	}
	st := c.stateCopy()
	if st.ClaudeID == "" || st.Mode == "" {
		t.Fatalf("state after the fixture: %+v", st)
	}

	c = newChat(&nopWriter{})
	c.output(append(lines[62], '\n'))
	if c.stateCopy().Mode != "auto" {
		t.Fatal("system/status did not set the mode")
	}
	c.output(append(lines[9], '\n'))
	if st := c.stateCopy(); st.ClaudeID != "876c33bf-dec6-43a9-a5eb-cb19659cc2e3" || st.ModelID == "" {
		t.Fatalf("system/init: %+v", st)
	}
}

// The replay buffer of a chat starts at a line.
func TestChatRingStartsAtLine(t *testing.T) {
	ss := &session{srv: New(Config{}), chat: newChat(&nopWriter{})}
	line := []byte(strings.Repeat("x", 999) + "\n")
	for range replaySize/len(line) + 50 {
		ss.emit(line)
	}
	ss.emit([]byte("abc"))
	if len(ss.ring) > replaySize || len(ss.ring) < replaySize-2000 || !bytes.HasPrefix(ss.ring, line) {
		t.Fatalf("ring of %d bytes starts %q", len(ss.ring), ss.ring[:20])
	}
}

func TestChatStateMethod(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "claude")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexec cat >/dev/null\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	s := New(Config{})
	info, err := s.startSession(proto.SessionStart{Kind: KindChat, Argv: []string{fake}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.session(info.ID).signal(9) }()
	raw, _ := json.Marshal(proto.SessionRef{ID: info.ID})
	res, err := s.call(proto.MChatState, raw)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res)
	if !bytes.Contains(b, []byte(`"models":[]`)) {
		t.Fatalf("state %s", b)
	}
	raw, _ = json.Marshal(proto.SessionRef{ID: 99})
	if _, err := s.call(proto.MChatState, raw); err == nil || err.Error() != "no session 99" {
		t.Fatalf("unknown session: %v", err)
	}
	sh, err := s.startSession(proto.SessionStart{Kind: "shell", Argv: []string{"/bin/sh"}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.session(sh.ID).signal(9) }()
	raw, _ = json.Marshal(proto.SessionRef{ID: sh.ID})
	if _, err := s.call(proto.MChatState, raw); err == nil || !strings.Contains(err.Error(), "is no chat") {
		t.Fatalf("shell session: %v", err)
	}
}

func TestChatSpinnerVerbs(t *testing.T) {
	c, _ := initChat(t)
	line := []byte(`{"type":"control_response","response":{"subtype":"success","request_id":"x","response":{"applied":{"model":"claude-haiku-5-5","effort":"medium"},"effective":{"spinnerVerbs":{"mode":"replace","verbs":["Zorping"," Blipping ","","Zorping"]}}}}}`)
	out := outLines(t, c.output(ownLine(t, line, "jad-2")))
	if len(out) != 1 {
		t.Fatalf("settings answer gave %q", out)
	}
	jsonEqual(t, []byte(out[0]), `{"type":"jad_state","mode":"default","model":"","model_id":"claude-haiku-5-5","effort":"medium","ultracode":false,"ultracode_available":false,"spinner_mode":"replace","spinner_verbs":["Zorping","Blipping"],"version":"2.1.352","plan":"Claude Max"}`)
	st := c.stateCopy()
	st.SpinnerVerbs[0] = "x"
	if c.stateCopy().SpinnerVerbs[0] == "x" {
		t.Fatal("the state copy shares the verbs")
	}
}

func TestSpinnerVerbsLimits(t *testing.T) {
	if m, v := spinnerVerbs("replace", []string{" ", ""}); m != "" || v != nil {
		t.Fatalf("no usable word gave %q %q", m, v)
	}
	if m, _ := spinnerVerbs("other", []string{"Zorping"}); m != "append" {
		t.Fatalf("an unknown mode gave %q", m)
	}
	many := make([]string, 0, chatVerbsMax+10)
	for i := range chatVerbsMax + 10 {
		many = append(many, fmt.Sprintf("W%d", i))
	}
	many = append(many, strings.Repeat("x", chatVerbMax+1), "\xff")
	if _, v := spinnerVerbs("append", many); len(v) != chatVerbsMax {
		t.Fatalf("got %d words", len(v))
	}
	if _, v := spinnerVerbs("append", []string{strings.Repeat("x", chatVerbMax+1), "\xff", "Ok"}); !slices.Equal(v, []string{"Ok"}) {
		t.Fatalf("got %q", v)
	}
}

func TestChatAnswers(t *testing.T) {
	c := newChat(&nopWriter{})
	c.output([]byte(`{"type":"control_request","request_id":"q1","request":{"subtype":"can_use_tool","tool_name":"AskUserQuestion","input":{"questions":[{"question":"Which?","options":[{"label":"A"}]}]}}}` + "\n"))
	c.output([]byte(`{"type":"control_request","request_id":"b1","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"ls"}}}` + "\n"))

	// Answers are only for AskUserQuestion, and the request stays open.
	if _, err := c.inputLine(proto.ChatCmd{Op: proto.ChatPerm, Request: "b1", Allow: true, Answers: map[string]string{"x": "y"}}); !errors.Is(err, ErrChatCmd) {
		t.Fatalf("answers for Bash: %v", err)
	}
	l, err := c.inputLine(proto.ChatCmd{Op: proto.ChatPerm, Request: "b1", Allow: true})
	if err != nil {
		t.Fatal(err)
	}
	jsonEqual(t, l, `{"type":"control_response","response":{"subtype":"success","request_id":"b1","response":{"behavior":"allow","updatedInput":{"command":"ls"}}}}`)

	big := map[string]string{"Which?": strings.Repeat("a", chatAnswerMax+1)}
	if _, err := c.inputLine(proto.ChatCmd{Op: proto.ChatPerm, Request: "q1", Allow: true, Answers: big}); !errors.Is(err, ErrChatCmd) {
		t.Fatalf("a long answer: %v", err)
	}
	l, err = c.inputLine(proto.ChatCmd{Op: proto.ChatPerm, Request: "q1", Allow: true, Answers: map[string]string{"Which?": "A"}})
	if err != nil {
		t.Fatal(err)
	}
	jsonEqual(t, l, `{"type":"control_response","response":{"subtype":"success","request_id":"q1","response":{"behavior":"allow","updatedInput":{"questions":[{"question":"Which?","options":[{"label":"A"}]}],"answers":{"Which?":"A"}}}}}`)
	if len(c.pending) != 0 || len(c.asks) != 0 {
		t.Fatalf("open requests %v %v", c.pending, c.asks)
	}
}
