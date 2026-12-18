package guest

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/scuq/aditor/internal/proto"
)

// Claude Code keeps each conversation as a transcript,
// ~/.claude/projects/<slug of the directory>/<session id>.jsonl. The guest
// lists these files as past chats and resumes one in a chat (ADR-011). The
// shapes are internal to Claude Code and pinned by testdata/chat-transcript.jsonl.

// chatID is the form of a session id of Claude Code.
var chatID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Limits of the history.
const (
	histScanMax    = 32 << 20 // the end of a transcript that a resume reads
	histLineMax    = 1 << 20  // a longer transcript line is skipped
	historyListMax = 100      // the newest transcripts in a list
	histHeadTail   = 64 << 10 // the bytes at each end of a transcript that a list reads
	histToolMax    = 8000     // the text of a tool result in a resumed chat
	histTitleMax   = 120      // the characters of a title
	histSlugMax    = 200      // a longer directory slug is not supported
)

// histMax is the converted old messages that a resumed chat shows. A
// variable, so a test can make it small.
var histMax = 192 << 10

// histSkip are the starts of user text that Claude Code adds itself.
var histSkip = []string{"<command-", "<local-command", "<system-reminder>", "<task-notification>"}

// transcriptDir returns the directory of the transcripts of the sessions
// that start in dir.
func (s *Server) transcriptDir(dir string) (string, error) {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return "", fmt.Errorf("directory %q is not absolute and clean", dir)
	}
	if s.cfg.Home == "" {
		return "", errors.New("no home directory")
	}
	slug := []byte(dir)
	for i, b := range slug {
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9') {
			slug[i] = '-'
		}
	}
	if len(slug) > histSlugMax {
		return "", errors.New("directory name too long")
	}
	return filepath.Join(s.cfg.Home, ".claude", "projects", string(slug)), nil
}

// openChats maps the claude session id of each running chat and Claude
// session to the guest session that runs it.
func (s *Server) openChats() map[string]uint32 {
	open := map[string]uint32{}
	for _, ss := range s.list() {
		info := ss.info()
		if !info.Running {
			continue
		}
		var id string
		if ss.chat != nil {
			ss.chat.mu.Lock()
			id = ss.chat.state.ClaudeID
			ss.chat.mu.Unlock()
		} else if info.Kind == "claude" && s.cfg.Home != "" {
			id = claudeSessionOf(s.cfg.Home, ss.cmd.Process.Pid)
		}
		if id != "" {
			open[id] = ss.id
		}
	}
	return open
}

// claudeSessionOf returns the session id of the Claude process pid, from
// ~/.claude/sessions/PID.json, or "".
func claudeSessionOf(home string, pid int) string {
	b, err := os.ReadFile(filepath.Join(home, ".claude", "sessions", strconv.Itoa(pid)+".json"))
	if err != nil {
		return ""
	}
	var meta struct {
		SessionID string `json:"sessionId"`
	}
	if json.Unmarshal(b, &meta) != nil || !validSessionID(meta.SessionID) {
		return ""
	}
	return meta.SessionID
}

// chatHistory lists the past chats of the directory p.Dir, newest first.
func (s *Server) chatHistory(p proto.ChatHistoryReq) ([]proto.ChatPast, error) {
	out := []proto.ChatPast{}
	if !filepath.IsAbs(p.Dir) || filepath.Clean(p.Dir) != p.Dir {
		return nil, fmt.Errorf("chat.history: directory %q is not absolute and clean", p.Dir)
	}
	dir, err := s.transcriptDir(p.Dir)
	if err != nil {
		return out, nil // no home, or a slug that Claude Code shortens
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out, nil
	}
	type cand struct {
		id   string
		info os.FileInfo
	}
	var cands []cand
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".jsonl")
		if !ok || !chatID.MatchString(id) || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		cands = append(cands, cand{id, info})
	}
	slices.SortFunc(cands, func(a, b cand) int { return b.info.ModTime().Compare(a.info.ModTime()) })
	if len(cands) > historyListMax {
		cands = cands[:historyListMax]
	}
	open := s.openChats()
	for _, c := range cands {
		past, ok := readPast(filepath.Join(dir, c.id+".jsonl"), c.info.Size())
		if !ok {
			continue
		}
		past.ID, past.Updated, past.Size, past.Open = c.id, c.info.ModTime().Unix(), c.info.Size(), open[c.id]
		out = append(out, past)
	}
	slices.SortStableFunc(out, func(a, b proto.ChatPast) int { return cmp.Compare(b.Updated, a.Updated) })
	return out, nil
}

// tLine holds the fields of a transcript line that the guest reads.
type tLine struct {
	Type             string          `json:"type"`
	IsSidechain      bool            `json:"isSidechain"`
	IsMeta           bool            `json:"isMeta"`
	IsCompactSummary bool            `json:"isCompactSummary"`
	Timestamp        string          `json:"timestamp"`
	GitBranch        string          `json:"gitBranch"`
	CustomTitle      string          `json:"customTitle"`
	AITitle          string          `json:"aiTitle"`
	LastPrompt       string          `json:"lastPrompt"`
	Summary          string          `json:"summary"`
	Message          json.RawMessage `json:"message"`
	// Origin is set on a user line that Claude Code made itself, as a task
	// notice or the hand-back of an agent.
	Origin struct {
		Kind string `json:"kind"`
	} `json:"origin"`
}

// parseLine reads a transcript line. A field of another type stays zero.
func parseLine(b []byte) (tLine, bool) {
	var l tLine
	err := json.Unmarshal(b, &l)
	var te *json.UnmarshalTypeError
	if err != nil && !errors.As(err, &te) {
		return l, false
	}
	return l, true
}

// titleScan finds the title of a transcript, from its lines in order.
type titleScan struct {
	custom, ai, last, summary, first string
}

func (t *titleScan) add(l *tLine) {
	switch l.Type {
	case "custom-title":
		if v := cleanTitle(l.CustomTitle); v != "" {
			t.custom = v
		}
	case "ai-title":
		if v := cleanTitle(l.AITitle); v != "" {
			t.ai = v
		}
	case "last-prompt":
		if v := cleanTitle(l.LastPrompt); v != "" {
			t.last = v
		}
	case "summary":
		if v := cleanTitle(l.Summary); v != "" {
			t.summary = v
		}
	case "user":
		if t.first == "" && !l.IsMeta {
			t.first = cleanTitle(promptText(l.Message))
		}
	}
}

func (t *titleScan) title() string {
	for _, v := range []string{t.custom, t.ai, t.last, t.summary, t.first} {
		if v != "" {
			return v
		}
	}
	return ""
}

// promptText returns the text of a user message: its string content or its
// first text block, or "" for text that Claude Code added itself.
func promptText(msg json.RawMessage) string {
	var m struct {
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(msg, &m) != nil {
		return ""
	}
	var text string
	if json.Unmarshal(m.Content, &text) != nil {
		var blocks []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		_ = json.Unmarshal(m.Content, &blocks)
		for _, b := range blocks {
			if b.Type == "text" {
				text = b.Text
				break
			}
		}
	}
	if skippedText(text) {
		return ""
	}
	return text
}

func skippedText(s string) bool {
	for _, p := range histSkip {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// cleanTitle makes one line of at most histTitleMax characters.
func cleanTitle(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= histTitleMax {
		return s
	}
	r := []rune(s)
	return strings.TrimRight(string(r[:histTitleMax]), " ") + "…"
}

// readPast reads the head and the tail of a transcript for its list entry.
// It reports false for a file that is not listed.
func readPast(path string, size int64) (proto.ChatPast, bool) {
	var past proto.ChatPast
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return past, false
	}
	defer f.Close()
	var head, tail [][]byte
	if size <= 2*histHeadTail {
		b, err := io.ReadAll(io.LimitReader(f, 2*histHeadTail))
		if err != nil {
			return past, false
		}
		head = splitLines(b, false, false)
	} else {
		hb := make([]byte, histHeadTail)
		if _, err := io.ReadFull(f, hb); err != nil {
			return past, false
		}
		tb := make([]byte, histHeadTail)
		if _, err := f.ReadAt(tb, size-histHeadTail); err != nil && err != io.EOF {
			return past, false
		}
		head, tail = splitLines(hb, false, true), splitLines(tb, true, false)
	}
	var ts titleScan
	branchSet := false
	for i, b := range head {
		l, ok := parseLine(b)
		if !ok {
			continue
		}
		if i == 0 && l.IsSidechain {
			return past, false
		}
		if past.Created == 0 && l.Timestamp != "" {
			if t, err := time.Parse(time.RFC3339Nano, l.Timestamp); err == nil {
				past.Created = t.Unix()
			}
		}
		if l.Type == "user" && !branchSet {
			past.Branch, branchSet = l.GitBranch, true
		}
		ts.add(&l)
	}
	for _, b := range tail {
		if l, ok := parseLine(b); ok {
			ts.add(&l)
		}
	}
	past.Title = ts.title()
	return past, past.Title != ""
}

// splitLines splits b at newlines and drops the empty lines. cutFirst and
// cutLast drop a line that the read cut.
func splitLines(b []byte, cutFirst, cutLast bool) [][]byte {
	if cutFirst {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			return nil
		}
		b = b[i+1:]
	}
	if cutLast {
		i := bytes.LastIndexByte(b, '\n')
		if i < 0 {
			return nil
		}
		b = b[:i]
	}
	var out [][]byte
	for _, l := range bytes.Split(b, []byte("\n")) {
		if len(bytes.TrimSpace(l)) > 0 {
			out = append(out, l)
		}
	}
	return out
}

// resumeHistory checks a resume of a past chat and returns the old messages
// to show, between the aditor_history lines. Nothing has started yet.
func (s *Server) resumeHistory(p proto.SessionStart) ([]byte, error) {
	if p.Kind != KindChat {
		return nil, errors.New("resume needs kind chat")
	}
	if !chatID.MatchString(p.Resume) {
		return nil, fmt.Errorf("resume: %q is no chat id", p.Resume)
	}
	dir := cmp.Or(p.Dir, s.cfg.WorkDir)
	tdir, err := s.transcriptDir(dir)
	if err != nil {
		return nil, fmt.Errorf("resume: %w", err)
	}
	path := filepath.Join(tdir, p.Resume+".jsonl")
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("resume: no past chat %s", p.Resume)
	}
	if n := s.openChats()[p.Resume]; n != 0 {
		return nil, fmt.Errorf("chat %s is open in session %d", p.Resume, n)
	}
	lines, title, dropped, err := readHistory(path)
	if err != nil {
		return nil, fmt.Errorf("resume: %w", err)
	}
	if title == "" {
		title = "Past chat"
	}
	out := appendJSONLine(nil, map[string]any{"type": "aditor_history", "phase": "begin", "id": p.Resume, "title": title, "dropped": dropped})
	for _, l := range lines {
		out = append(append(out, l...), '\n')
	}
	return appendJSONLine(out, map[string]any{"type": "aditor_history", "phase": "end", "id": p.Resume}), nil
}

// readHistory converts the user and assistant lines of a transcript. It
// returns the newest lines that fit histMax, the title, and the count of
// the converted lines that it left out.
func readHistory(path string) ([][]byte, string, int, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, "", 0, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, "", 0, err
	}
	skipFirst := false
	if fi.Size() > histScanMax {
		if _, err := f.Seek(fi.Size()-histScanMax, io.SeekStart); err != nil {
			return nil, "", 0, err
		}
		skipFirst = true
	}
	r := bufio.NewReaderSize(f, 64<<10)
	var (
		ts      titleScan
		kept    [][]byte
		total   int
		dropped int
	)
	for {
		b, long, err := readLine(r, histLineMax)
		if len(b) > 0 || long {
			if skipFirst || long {
				skipFirst = false
			} else if l, ok := parseLine(b); ok {
				ts.add(&l)
				if c := convertLine(&l); c != nil {
					kept = append(kept, c)
					total += len(c) + 1
					for total > histMax && len(kept) > 0 {
						total -= len(kept[0]) + 1
						kept = kept[1:]
						dropped++
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
	return kept, ts.title(), dropped, nil
}

// readLine reads one line without its newline. A line over max is not kept:
// long is true and b is nil.
func readLine(r *bufio.Reader, max int) (b []byte, long bool, err error) {
	for {
		part, err := r.ReadSlice('\n')
		if !long {
			if len(b)+len(part) > max+1 {
				long, b = true, nil
			} else {
				b = append(b, part...)
			}
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		return bytes.TrimSuffix(b, []byte("\n")), long, err
	}
}

// convertLine returns the line of a resumed chat for a transcript line, or
// nil for a line that is not shown.
func convertLine(l *tLine) []byte {
	if l.Type != "user" && l.Type != "assistant" || l.IsSidechain || l.IsMeta || l.IsCompactSummary {
		return nil
	}
	if l.Type == "user" && l.Origin.Kind != "" && l.Origin.Kind != "user" && l.Origin.Kind != "human" {
		return nil // the chat shows the agent map, not these lines
	}
	var out []byte
	if l.Type == "user" {
		var m struct {
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(l.Message, &m) != nil || len(m.Content) == 0 {
			return nil
		}
		var text string
		if json.Unmarshal(m.Content, &text) == nil {
			if skippedText(text) {
				return nil
			}
		} else {
			m.Content = cutToolResults(m.Content)
		}
		out = marshalLine(map[string]any{
			"type": "user", "message": map[string]any{"role": "user", "content": m.Content}, "aditor_history": true,
		})
	} else {
		var m struct {
			ID      string          `json:"id"`
			Role    string          `json:"role"`
			Model   string          `json:"model"`
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(l.Message, &m) != nil || len(m.Content) == 0 {
			return nil
		}
		out = marshalLine(map[string]any{
			"type":           "assistant",
			"message":        map[string]any{"id": m.ID, "role": cmp.Or(m.Role, "assistant"), "model": m.Model, "content": m.Content},
			"aditor_history": true,
		})
	}
	if out == nil {
		return nil
	}
	if bytes.Contains(out, []byte("image")) || bytes.Contains(out, []byte("document")) {
		if b, ok := stripAttachments(out, nil); ok {
			return b
		}
	}
	return out
}

// cutToolResults cuts the text of each tool_result block of a content array
// to histToolMax bytes.
func cutToolResults(content json.RawMessage) json.RawMessage {
	if !bytes.Contains(content, []byte(`"tool_result"`)) {
		return content
	}
	dec := json.NewDecoder(bytes.NewReader(content))
	dec.UseNumber()
	var blocks []any
	if dec.Decode(&blocks) != nil {
		return content
	}
	cut := func(s string) string {
		if len(s) <= histToolMax {
			return s
		}
		return cutUTF8(s, histToolMax) + "\n… (cut)"
	}
	for _, x := range blocks {
		b, _ := x.(map[string]any)
		if b == nil || b["type"] != "tool_result" {
			continue
		}
		switch c := b["content"].(type) {
		case string:
			b["content"] = cut(c)
		case []any:
			for _, y := range c {
				if tb, _ := y.(map[string]any); tb != nil && tb["type"] == "text" {
					if s, ok := tb["text"].(string); ok {
						tb["text"] = cut(s)
					}
				}
			}
		}
	}
	if b := marshalLine(blocks); b != nil {
		return b
	}
	return content
}

// marshalLine returns v as compact JSON without a newline, or nil.
func marshalLine(v any) []byte {
	b := appendJSONLine(nil, v)
	if b == nil {
		return nil
	}
	return b[:len(b)-1]
}
