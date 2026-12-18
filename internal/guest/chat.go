package guest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"

	"github.com/scuq/aditor/internal/proto"
)

// KindChat is the session kind of Claude Code headless over stream-json
// (ADR-010). Its process runs on pipes, not on a pseudoterminal.
const KindChat = "chat"

// chatFlags are the flags that make claude -p a chat on stdin and stdout.
// The guest adds them, so a chat session never runs without them. With
// --replay-user-messages the messages of the user are in the output, so a
// replay of the buffer shows them.
var chatFlags = []string{
	"-p", "--input-format", "stream-json", "--output-format", "stream-json",
	"--verbose", "--include-partial-messages", "--replay-user-messages",
	"--permission-prompts", "host", "--permission-prompt-tool", "stdio",
}

// chatModes are the permission modes that the browser may set. The modes that
// skip the prompts are not among them.
var chatModes = map[string]bool{"default": true, "acceptEdits": true, "plan": true}

// Limits of a chat.
const (
	chatTextMax    = 256 << 10 // one message of the user
	chatPendingMax = 64        // open permission requests
	chatLineMax    = 1 << 20   // a longer output line is not parsed for requests
)

// chat is the stream-json side of a chat session. The guest builds every
// input line itself from a ChatCmd; the browser never writes stdin.
type chat struct {
	wmu sync.Mutex // serializes the lines on stdin
	in  io.WriteCloser

	mu      sync.Mutex
	pending map[string]json.RawMessage // request_id of can_use_tool -> the tool input
	line    []byte                     // the start of an output line without its newline
	long    bool                       // the line is over chatLineMax and is skipped
	nextReq int
}

func newChat(in io.WriteCloser) *chat {
	return &chat{in: in, pending: map[string]json.RawMessage{}}
}

// output takes the output of the process, as it comes, and notes the
// permission requests in it.
func (c *chat) output(b []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\n')
		part := b
		if i >= 0 {
			part = b[:i]
		}
		if !c.long {
			if len(c.line)+len(part) > chatLineMax {
				c.long, c.line = true, c.line[:0]
			} else {
				c.line = append(c.line, part...)
			}
		}
		if i < 0 {
			return
		}
		if !c.long {
			c.noteLine(c.line)
		}
		c.line, c.long = c.line[:0], false
		b = b[i+1:]
	}
}

// noteLine keeps the input of a can_use_tool request, so that an answer of
// the user can allow exactly the call that Claude asked for. A
// control_cancel_request closes the request: Claude no longer waits for it.
func (c *chat) noteLine(line []byte) {
	if bytes.Contains(line, []byte(`"control_cancel_request"`)) {
		var m struct {
			Type      string `json:"type"`
			RequestID string `json:"request_id"`
		}
		if json.Unmarshal(line, &m) == nil && m.Type == "control_cancel_request" {
			delete(c.pending, m.RequestID)
		}
		return
	}
	if !bytes.Contains(line, []byte(`"control_request"`)) {
		return
	}
	var m struct {
		Type      string `json:"type"`
		RequestID string `json:"request_id"`
		Request   struct {
			Subtype string          `json:"subtype"`
			Input   json.RawMessage `json:"input"`
		} `json:"request"`
	}
	if json.Unmarshal(line, &m) != nil || m.Type != "control_request" || m.Request.Subtype != "can_use_tool" || m.RequestID == "" {
		return
	}
	if len(c.pending) >= chatPendingMax {
		return // Claude waits for an answer that the user cannot give; interrupt ends it
	}
	in := m.Request.Input
	if len(in) == 0 {
		in = json.RawMessage(`{}`)
	}
	c.pending[m.RequestID] = in
}

// Errors of the chat commands.
var (
	ErrChatCmd     = errors.New("chat: bad command")
	ErrChatRequest = errors.New("chat: no open permission request with this id")
)

// inputLine returns the stdin line for cmd.
func (c *chat) inputLine(cmd proto.ChatCmd) ([]byte, error) {
	switch cmd.Op {
	case proto.ChatSend:
		if cmd.Text == "" || len(cmd.Text) > chatTextMax {
			return nil, fmt.Errorf("%w: text of 1 to %d bytes", ErrChatCmd, chatTextMax)
		}
		return json.Marshal(map[string]any{
			"type":    "user",
			"message": map[string]any{"role": "user", "content": cmd.Text},
		})
	case proto.ChatPerm:
		c.mu.Lock()
		in, ok := c.pending[cmd.Request]
		delete(c.pending, cmd.Request)
		c.mu.Unlock()
		if !ok {
			return nil, ErrChatRequest
		}
		var r map[string]any
		if cmd.Allow {
			r = map[string]any{"behavior": "allow", "updatedInput": in}
		} else {
			msg := cmd.Message
			if msg == "" {
				msg = "The user declined."
			}
			if len(msg) > 4096 {
				msg = msg[:4096]
			}
			r = map[string]any{"behavior": "deny", "message": msg}
		}
		return json.Marshal(map[string]any{
			"type":     "control_response",
			"response": map[string]any{"subtype": "success", "request_id": cmd.Request, "response": r},
		})
	case proto.ChatInterrupt:
		return c.control(map[string]any{"subtype": "interrupt"})
	case proto.ChatMode:
		if !chatModes[cmd.Mode] {
			return nil, fmt.Errorf("%w: mode %q", ErrChatCmd, cmd.Mode)
		}
		return c.control(map[string]any{"subtype": "set_permission_mode", "mode": cmd.Mode})
	}
	return nil, fmt.Errorf("%w: op %q", ErrChatCmd, cmd.Op)
}

func (c *chat) control(req map[string]any) ([]byte, error) {
	c.mu.Lock()
	c.nextReq++
	id := "aditor-" + strconv.Itoa(c.nextReq)
	c.mu.Unlock()
	return json.Marshal(map[string]any{"type": "control_request", "request_id": id, "request": req})
}

// do writes the line of cmd to the process.
func (c *chat) do(cmd proto.ChatCmd) error {
	line, err := c.inputLine(cmd)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, err = c.in.Write(append(line, '\n'))
	return err
}

// chatArgv returns the command line of a chat: the program, the chat flags,
// then the other arguments of the daemon.
func chatArgv(argv []string) []string {
	out := append([]string{argv[0]}, chatFlags...)
	return append(out, argv[1:]...)
}
