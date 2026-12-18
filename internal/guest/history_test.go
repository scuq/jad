package guest

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/scuq/aditor/internal/proto"
)

const (
	pastA = "d1c56b55-49c0-4952-9506-610438b0027b"
	pastB = "11111111-2222-4333-8444-555555555555"
	pastC = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
)

// historyEnv is a guest with a home directory, a session directory, and the
// transcript fixture as the past chat pastA.
type historyEnv struct {
	s    *Server
	home string
	dir  string // the session directory
	tdir string // its transcripts
}

func newHistoryEnv(t *testing.T) *historyEnv {
	t.Helper()
	home := t.TempDir()
	dir := t.TempDir()
	s := New(Config{Home: home})
	tdir, err := s.transcriptDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tdir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("testdata/chat-transcript.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tdir, pastA+".jsonl"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	return &historyEnv{s: s, home: home, dir: dir, tdir: tdir}
}

func (e *historyEnv) list(t *testing.T) []proto.ChatPast {
	t.Helper()
	list, err := e.s.chatHistory(proto.ChatHistoryReq{Dir: e.dir})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// fakeClaude writes a fake claude that notes its start in a file and
// echoes stdin.
func fakeClaude(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	mark := filepath.Join(dir, "ran")
	fake := filepath.Join(dir, "claude")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\necho \"ARGS $*\" > "+mark+"\nexec cat\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return fake, mark
}

func TestTranscriptDir(t *testing.T) {
	s := New(Config{Home: "/home/aditor"})
	if d, err := s.transcriptDir("/work"); err != nil || d != "/home/aditor/.claude/projects/-work" {
		t.Fatalf("dir %q, %v", d, err)
	}
	if d, _ := s.transcriptDir("/tmp/claude-1001/s/a_b.c"); d != "/home/aditor/.claude/projects/-tmp-claude-1001-s-a-b-c" {
		t.Fatalf("dir %q", d)
	}
	for _, bad := range []string{"work", "/work/../etc", "/work/", "/" + strings.Repeat("a", 200)} {
		if _, err := s.transcriptDir(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	if _, err := New(Config{}).transcriptDir("/work"); err == nil {
		t.Fatal("no error without a home")
	}
}

func TestChatHistoryList(t *testing.T) {
	e := newHistoryEnv(t)
	list := e.list(t)
	if len(list) != 1 {
		t.Fatalf("list %+v", list)
	}
	p := list[0]
	if p.ID != pastA || p.Title != "Kiwi memory test" || p.Branch != "HEAD" || p.Size != 63757 || p.Open != 0 {
		t.Fatalf("entry %+v", p)
	}
	if want, _ := time.Parse(time.RFC3339, "2026-12-18T21:04:06.105Z"); p.Created != want.Unix() {
		t.Fatalf("created %d", p.Created)
	}

	// Without the custom title, the last prompt is the title.
	path := filepath.Join(e.tdir, pastA+".jsonl")
	b, _ := os.ReadFile(path)
	var keep [][]byte
	for _, l := range bytes.SplitAfter(b, []byte("\n")) {
		if !bytes.Contains(l, []byte(`"custom-title"`)) {
			keep = append(keep, l)
		}
	}
	if err := os.WriteFile(path, bytes.Join(keep, nil), 0o600); err != nil {
		t.Fatal(err)
	}
	if list := e.list(t); len(list) != 1 || list[0].Title != "Describe it." {
		t.Fatalf("list %+v", list)
	}

	// A newer chat comes first; a sidechain, another name and a symlink are
	// not listed.
	first := `{"type":"user","isSidechain":false,"message":{"role":"user","content":"  Fix   the\nbuild  "},"timestamp":"2026-12-18T10:00:00Z","gitBranch":"main"}` + "\n"
	if err := os.WriteFile(filepath.Join(e.tdir, pastB+".jsonl"), []byte(first), 0o600); err != nil {
		t.Fatal(err)
	}
	side := `{"type":"user","isSidechain":true,"message":{"role":"user","content":"agent"}}` + "\n"
	if err := os.WriteFile(filepath.Join(e.tdir, pastC+".jsonl"), []byte(side), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(e.tdir, "notes.jsonl"), []byte(first), 0o600)
	_ = os.WriteFile(filepath.Join(e.tdir, "ABCDEF01-2222-4333-8444-555555555555.jsonl"), []byte(first), 0o600)
	if err := os.Symlink(path, filepath.Join(e.tdir, "99999999-2222-4333-8444-555555555555.jsonl")); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	list = e.list(t)
	if len(list) != 2 || list[0].ID != pastB || list[1].ID != pastA || list[0].Title != "Fix the build" || list[0].Branch != "main" {
		t.Fatalf("list %+v", list)
	}

	// A running chat of that id is open.
	fake, _ := fakeClaude(t)
	info, err := e.s.startSession(proto.SessionStart{Kind: KindChat, Argv: []string{fake}, Dir: e.dir})
	if err != nil {
		t.Fatal(err)
	}
	ss := e.s.session(info.ID)
	defer func() { _ = ss.signal(9) }()
	ss.chat.mu.Lock()
	ss.chat.state.ClaudeID = pastA
	ss.chat.mu.Unlock()
	if list := e.list(t); list[1].Open != info.ID || list[0].Open != 0 {
		t.Fatalf("list %+v", list)
	}

	if _, err := e.s.chatHistory(proto.ChatHistoryReq{Dir: "work"}); err == nil {
		t.Fatal("a relative directory passed")
	}
	if list, err := New(Config{}).chatHistory(proto.ChatHistoryReq{Dir: e.dir}); err != nil || list == nil || len(list) != 0 {
		t.Fatalf("without a home: %v, %v", list, err)
	}
}

func TestCleanTitle(t *testing.T) {
	if got := cleanTitle(" a \n\t b "); got != "a b" {
		t.Fatalf("%q", got)
	}
	long := strings.Repeat("ä", 130)
	if got := cleanTitle(long); got != strings.Repeat("ä", 120)+"…" {
		t.Fatalf("%q", got)
	}
}

func TestResumeRefusals(t *testing.T) {
	e := newHistoryEnv(t)
	fake, mark := fakeClaude(t)
	if err := os.Symlink(filepath.Join(e.tdir, pastA+".jsonl"), filepath.Join(e.tdir, pastB+".jsonl")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		kind, id, want string
	}{
		{"shell", pastA, "resume needs kind chat"},
		{KindChat, "../" + pastA, "no chat id"},
		{KindChat, "not-a-uuid", "no chat id"},
		{KindChat, strings.ToUpper(pastA), "no chat id"},
		{KindChat, pastC, "no past chat"},
		{KindChat, pastB, "no past chat"}, // a symlink
	} {
		_, err := e.s.startSession(proto.SessionStart{Kind: tc.kind, Argv: []string{fake}, Dir: e.dir, Resume: tc.id})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %q: %v", tc.kind, tc.id, err)
		}
	}
	if len(e.s.list()) != 0 {
		t.Fatal("a refused resume started a session")
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("a refused resume started the process")
	}

	// An open chat is not resumed twice.
	info, err := e.s.startSession(proto.SessionStart{Kind: KindChat, Argv: []string{fake}, Dir: e.dir, Resume: pastA})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = e.s.session(info.ID).signal(9) }()
	_, err = e.s.startSession(proto.SessionStart{Kind: KindChat, Argv: []string{fake}, Dir: e.dir, Resume: pastA})
	if err == nil || !strings.Contains(err.Error(), "is open in session") {
		t.Fatalf("second resume: %v", err)
	}
}

func TestResume(t *testing.T) {
	e := newHistoryEnv(t)
	fake, _ := fakeClaude(t)
	info, err := e.s.startSession(proto.SessionStart{Kind: KindChat, Argv: []string{fake, "--model", "m"}, Dir: e.dir, Resume: pastA})
	if err != nil {
		t.Fatal(err)
	}
	ss := e.s.session(info.ID)
	defer func() { _ = ss.signal(9) }()
	want := append(append([]string{fake}, chatFlags...), "--resume", pastA, "--model", "m")
	if strings.Join(info.Argv, " ") != strings.Join(want, " ") {
		t.Fatalf("argv %q", info.Argv)
	}

	ss.mu.Lock()
	ring := append([]byte{}, ss.ring...)
	ss.mu.Unlock()
	lines := strings.Split(string(ring), "\n")
	var begin struct {
		Type, Phase, ID, Title string
		Dropped                int
	}
	if err := json.Unmarshal([]byte(lines[0]), &begin); err != nil || begin.Type != "aditor_history" || begin.Phase != "begin" ||
		begin.ID != pastA || begin.Title != "Kiwi memory test" || begin.Dropped != 0 {
		t.Fatalf("first line %q", lines[0])
	}
	end := -1
	users, assistants, attachments := 0, 0, 0
	for i, l := range lines[1:] {
		if strings.HasPrefix(l, `{"type":"aditor_history","phase":"end"`) || strings.Contains(l, `"phase":"end"`) {
			end = i + 1
			break
		}
		var m struct {
			Type    string `json:"type"`
			History bool   `json:"aditor_history"`
		}
		if err := json.Unmarshal([]byte(l), &m); err != nil || !m.History {
			t.Fatalf("line %q", l)
		}
		switch m.Type {
		case "user":
			users++
		case "assistant":
			assistants++
		default:
			t.Fatalf("line of type %q", m.Type)
		}
		if strings.Contains(l, `"data"`) || strings.Contains(l, "[Image: source:") || strings.Contains(l, `"requestId"`) {
			t.Fatalf("line %q", l)
		}
		attachments += strings.Count(l, `"aditor_attachment"`)
	}
	if end < 0 || users != 10-1 || assistants != 12 || attachments != 3 {
		t.Fatalf("end %d, %d user, %d assistant, %d attachments", end, users, assistants, attachments)
	}

	// The state names the resumed chat at once.
	if st, _ := ss.chatState(); st.ClaudeID != pastA {
		t.Fatalf("claude id %q", st.ClaudeID)
	}
}

func TestResumeDropsOldMessages(t *testing.T) {
	old := histMax
	histMax = 600
	t.Cleanup(func() { histMax = old })
	e := newHistoryEnv(t)
	b, _, dropped, err := readHistory(filepath.Join(e.tdir, pastA+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, l := range b {
		total += len(l) + 1
	}
	if dropped == 0 || len(b) == 0 || total > histMax {
		t.Fatalf("%d lines of %d bytes, %d dropped", len(b), total, dropped)
	}
	// The newest message is kept.
	if !bytes.Contains(b[len(b)-1], []byte("I can't see an image")) {
		t.Fatalf("last line %s", b[len(b)-1])
	}
}

func TestConvertCutsToolResults(t *testing.T) {
	big := strings.Repeat("ü", histToolMax)
	l, _ := parseLine([]byte(`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t","content":"` + big + `"}]}}`))
	out := convertLine(&l)
	var m struct {
		Message struct {
			Content []struct {
				Content string `json:"content"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	c := m.Message.Content[0].Content
	if !strings.HasSuffix(c, "\n… (cut)") || len(c) > histToolMax+20 {
		t.Fatalf("content of %d bytes", len(c))
	}
	for _, skip := range []string{`<command-name>/x</command-name>`, `<local-command-stdout>`, `<system-reminder>x`} {
		l, _ := parseLine([]byte(`{"type":"user","message":{"role":"user","content":"` + skip + `"}}`))
		if convertLine(&l) != nil {
			t.Errorf("%q is shown", skip)
		}
	}
	l, _ = parseLine([]byte(`{"type":"user","isMeta":true,"message":{"role":"user","content":"meta"}}`))
	if convertLine(&l) != nil {
		t.Error("a meta line is shown")
	}
}

func TestHistorySkipsLinesOfClaude(t *testing.T) {
	for _, raw := range []string{
		`{"type":"user","origin":{"kind":"task-notification"},"message":{"role":"user","content":"<task-notification>x</task-notification>"}}`,
		`{"type":"user","isMeta":true,"origin":{"kind":"peer","handback":true},"message":{"role":"user","content":"Another Claude session sent a message"}}`,
	} {
		var l tLine
		if err := json.Unmarshal([]byte(raw), &l); err != nil {
			t.Fatal(err)
		}
		if out := convertLine(&l); out != nil {
			t.Errorf("converted %s", out)
		}
	}
	var l tLine
	if err := json.Unmarshal([]byte(`{"type":"user","message":{"role":"user","content":"hello"}}`), &l); err != nil || convertLine(&l) == nil {
		t.Errorf("a message of the user is skipped: %v", err)
	}
	if !skippedText("<task-notification>\n<task-id>a</task-id>") {
		t.Error("a task notice can be a title")
	}
}
