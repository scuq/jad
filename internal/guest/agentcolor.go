package guest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/scuq/jad/internal/proto"
)

// agentColors are the colors that /color of Claude Code sets. "default"
// clears the color.
var agentColors = map[string]bool{
	"red": true, "blue": true, "green": true, "yellow": true,
	"purple": true, "orange": true, "pink": true, "cyan": true,
}

// colorWatch follows the transcript of one Claude process. Claude Code keeps
// ~/.claude/sessions/PID.json with the id of its session, and writes a line
// {"type":"agent-color","agentColor":"green"} to the transcript of that
// session for each /color. It also writes {"type":"ai-title"} when it
// generates a title, and {"type":"custom-title"} for each /rename. These
// files are internal to Claude Code: without them, the session has no color
// and no title, and nothing else changes.
type colorWatch struct {
	sid    string // the Claude session id that path belongs to
	path   string // the transcript; empty until it is found
	off    int64  // the bytes of the transcript already read
	color  string
	ai     string // the last generated title
	custom string // the last title of /rename
}

// title returns the title of the conversation: the title of /rename, else
// the generated one.
func (w *colorWatch) title() string {
	if w.custom != "" {
		return w.custom
	}
	return w.ai
}

// update reads what Claude Code wrote since the last call and returns the
// current color of the process pid.
func (w *colorWatch) update(home string, pid int) string {
	b, err := os.ReadFile(filepath.Join(home, ".claude", "sessions", strconv.Itoa(pid)+".json"))
	if err != nil {
		return w.color
	}
	var meta struct {
		SessionID string `json:"sessionId"`
	}
	if json.Unmarshal(b, &meta) != nil {
		return w.color
	}
	return w.follow(home, meta.SessionID)
}

// follow reads what Claude Code wrote to the transcript of the session sid
// since the last call and returns the current color.
func (w *colorWatch) follow(home, sid string) string {
	if !validSessionID(sid) {
		return w.color
	}
	if sid != w.sid {
		// A new or resumed conversation: its transcript holds its color.
		*w = colorWatch{sid: sid}
	}
	if w.path == "" {
		m, _ := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", w.sid+".jsonl"))
		if len(m) == 0 {
			return w.color
		}
		w.path = m[0]
	}
	f, err := os.Open(w.path)
	if err != nil {
		return w.color
	}
	defer f.Close()
	if _, err := f.Seek(w.off, io.SeekStart); err != nil {
		return w.color
	}
	// A line of /color or of a title is short. A longer line, as of a
	// request, goes by in pieces of the buffer size and is not parsed.
	r := bufio.NewReaderSize(f, 64<<10)
	long := false
	for {
		line, err := r.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			w.off += int64(len(line))
			long = true
			continue
		}
		if err != nil {
			break // a line without its newline yet: read it again next time
		}
		w.off += int64(len(line))
		if !long && (bytes.Contains(line, []byte(`"agent-color"`)) || bytes.Contains(line, []byte(`-title"`))) {
			var e struct {
				Type   string `json:"type"`
				Color  string `json:"agentColor"`
				AI     string `json:"aiTitle"`
				Custom string `json:"customTitle"`
			}
			if json.Unmarshal(line, &e) == nil {
				switch e.Type {
				case "agent-color":
					if agentColors[e.Color] {
						w.color = e.Color
					} else if e.Color == "default" || e.Color == "" {
						w.color = ""
					}
				case "ai-title":
					if v := cleanTitle(e.AI); v != "" {
						w.ai = v
					}
				case "custom-title":
					w.custom = cleanTitle(e.Custom) // an empty /rename clears it
				}
			}
		}
		long = false
	}
	return w.color
}

// validSessionID admits the UUIDs of Claude Code, and nothing that a glob or
// a path would read as more than a name.
func validSessionID(s string) bool {
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c == '-') {
			return false
		}
	}
	return true
}

// colorLoop gives each running Claude session and chat the color that
// /color set in it and the title of its conversation, and tells the daemon
// of each change.
func (s *Server) colorLoop(done <-chan struct{}) {
	watches := map[uint32]*colorWatch{}
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
		}
		seen := map[uint32]bool{}
		for _, ss := range s.list() {
			if ss.meta.Kind == "codex" {
				s.codexResume(ss)
				continue
			}
			if ss.meta.Kind != "claude" && ss.chat == nil {
				continue
			}
			ss.mu.Lock()
			running := ss.meta.Running
			ss.mu.Unlock()
			if !running {
				continue
			}
			seen[ss.id] = true
			w := watches[ss.id]
			if w == nil {
				w = &colorWatch{}
				watches[ss.id] = w
			}
			var c string
			if ss.chat != nil {
				// A chat knows its session id from the init line of Claude.
				c = w.follow(s.cfg.Home, ss.chat.stateCopy().ClaudeID)
			} else {
				c = w.update(s.cfg.Home, ss.cmd.Process.Pid)
			}
			title := w.title()
			ss.mu.Lock()
			resume := ""
			if validSessionID(w.sid) {
				resume = w.sid
			}
			changed := ss.meta.Color != c || ss.meta.Title != title || ss.meta.Resume != resume
			ss.meta.Color = c
			ss.meta.Title = title
			ss.meta.Resume = resume
			info := ss.meta
			ss.mu.Unlock()
			if changed {
				s.sendEvent(proto.TopicSessionMeta, info)
			}
		}
		for id := range watches {
			if !seen[id] {
				delete(watches, id)
			}
		}
	}
}
