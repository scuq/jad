package guest

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/scuq/jad/internal/proto"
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

// chatModes are the permission modes that the browser may set (ADR-011).
// The modes that skip the prompts are not among them.
var chatModes = map[string]bool{"default": true, "acceptEdits": true, "plan": true, "auto": true}

// chatEfforts are the effort levels, from low to high.
var chatEfforts = []string{"low", "medium", "high", "xhigh", "max"}

// chatTypes are the media types of attached files.
var chatTypes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
	"application/pdf": true, "text/plain": true,
}

// chatModelValue is the form of a model value of initialize.
var chatModelValue = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:\[\]-]{0,99}$`)

// Limits of a chat.
const (
	chatTextMax    = 256 << 10 // one message of the user
	chatPendingMax = 64        // open permission requests
	chatAnswersMax = 16        // answers of one AskUserQuestion
	chatAnswerMax  = 4096      // bytes of one question or answer
	chatLineMax    = 1 << 20   // a longer output line is skipped
	chatFilesMax   = 8         // files of one message
	chatFilesBytes = 512 << 10 // the decoded bytes of all files of one message
	chatNameMax    = 255       // the name of a file, in bytes
	chatOwnMax     = 64        // open control requests of the guest
	chatNamesMax   = 16        // messages in the FIFO of image names
	chatModelsMax  = 32        // entries of the model list
	chatStrMax     = 200       // one string of a model entry, in bytes
	chatErrMax     = 500       // the error of a control response, in bytes
	chatVerbsMax   = 100       // words of spinnerVerbs
	chatVerbMax    = 60        // one word of spinnerVerbs, in bytes
)

// ownReq is a control request that the guest wrote itself.
type ownReq struct {
	op    string // init, settings, mode, model, effort, ultracode, interrupt, or an op of a sequence
	value string // mode, model or effort: the value that was asked for
	on    bool   // ultracode
	// done gets the answer of a request of a sequence (chatmcp.go); the
	// answer then writes no line.
	done chan ownResult
}

// chat is the stream-json side of a chat session. The guest builds every
// input line itself from a ChatCmd; the browser never writes stdin. It also
// filters the output line by line (ADR-011).
type chat struct {
	wmu sync.Mutex // serializes the lines on stdin
	in  io.WriteCloser

	mu      sync.Mutex
	pending map[string]json.RawMessage // request_id of can_use_tool -> the tool input
	asks    map[string]bool            // request_ids of AskUserQuestion: the only ones that take answers
	own     map[string]ownReq          // request_id of an own control request
	names   [][]string                 // FIFO of the image names of sent messages
	state   proto.ChatState
	line    []byte // the start of an output line without its newline
	long    bool   // the line is over chatLineMax and is skipped
	longN   int    // the bytes of the skipped line
	nextReq int

	// MCP servers and plugins (ADR-016), see chatmcp.go.
	elicits   map[string]elicitReq  // request_id of an open elicitation
	dir       string                // the session directory
	env       []string              // the environment of claude
	claude    string                // the program of claude
	project   map[string]mcpProject // the servers of .mcp.json
	approved  map[string]string     // approved servers of .mcp.json -> hash of the configuration
	rows      []proto.ChatMCPServer // the last server list of claude
	authPorts map[string]int        // server -> callback port of the open OAuth sign-in
	inject    func([]byte)          // writes lines of the guest to the session
	seqMu     sync.Mutex            // one sequence of MCP requests at a time

	// Side questions (btw.go).
	btwRun  int                // side questions that run
	btwNext int                // the id of the last side question
	btwCtx  context.Context    // ends with the chat
	btwStop context.CancelFunc // ends btwCtx
}

func newChat(in io.WriteCloser) *chat {
	ctx, stop := context.WithCancel(context.Background())
	return &chat{
		btwCtx: ctx, btwStop: stop,
		in: in, pending: map[string]json.RawMessage{}, asks: map[string]bool{}, own: map[string]ownReq{},
		elicits: map[string]elicitReq{}, project: map[string]mcpProject{}, approved: map[string]string{},
		state: proto.ChatState{Models: []proto.ChatModelInfo{}},
	}
}

// start asks claude for the model list and the settings. The answers come
// before the first message of the user.
func (c *chat) start() {
	for _, op := range []string{"init", "settings"} {
		req := map[string]any{"subtype": "initialize"}
		if op == "settings" {
			req = map[string]any{"subtype": "get_settings"}
		}
		line, id, err := c.control(ownReq{op: op}, req)
		if err != nil {
			return
		}
		if c.write(line) != nil {
			c.forget(id)
			return
		}
	}
}

// stateCopy returns a copy of the chat state.
func (c *chat) stateCopy() proto.ChatState {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.state
	st.Models = slices.Clone(c.state.Models)
	st.SpinnerVerbs = slices.Clone(c.state.SpinnerVerbs)
	st.MCP = slices.Clone(c.state.MCP)
	st.PluginOffers = slices.Clone(c.state.PluginOffers)
	if st.Models == nil {
		st.Models = []proto.ChatModelInfo{}
	}
	return st
}

// output takes the output of the process, as it comes, and returns the
// complete lines to pass on, filtered.
func (c *chat) output(b []byte) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []byte
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\n')
		part := b
		if i >= 0 {
			part = b[:i]
		}
		if c.long {
			c.longN += len(part)
		} else if len(c.line)+len(part) > chatLineMax {
			c.long, c.longN, c.line = true, len(c.line)+len(part), c.line[:0]
		} else {
			c.line = append(c.line, part...)
		}
		if i < 0 {
			break
		}
		out = c.endLine(out)
		b = b[i+1:]
	}
	return out
}

// flush returns the rest of a line that has no newline at the end of the
// output.
func (c *chat) flush() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.long && len(c.line) == 0 {
		return nil
	}
	return c.endLine(nil)
}

func (c *chat) endLine(out []byte) []byte {
	if c.long {
		out = appendJSONLine(out, map[string]any{"type": "jad_skipped", "bytes": c.longN})
	} else {
		out = c.filterLine(out, c.line)
	}
	c.line, c.long, c.longN = c.line[:0], false, 0
	return out
}

// lineHead holds the fields of an output line that the filter reads.
type lineHead struct {
	Type           string          `json:"type"`
	Subtype        json.RawMessage `json:"subtype"`
	RequestID      json.RawMessage `json:"request_id"`
	SessionID      json.RawMessage `json:"session_id"`
	Model          json.RawMessage `json:"model"`
	PermissionMode json.RawMessage `json:"permissionMode"`
	IsReplay       json.RawMessage `json:"isReplay"`
	Request        json.RawMessage `json:"request"`
	Response       json.RawMessage `json:"response"`
}

// str returns raw as a string, or "" if it is no JSON string.
func str(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

// filterLine appends what is passed on for one complete output line.
func (c *chat) filterLine(out, line []byte) []byte {
	var h lineHead
	if t := bytes.TrimLeft(line, " \t\r"); len(t) == 0 || t[0] != '{' || json.Unmarshal(line, &h) != nil {
		return append(append(out, line...), '\n')
	}
	switch h.Type {
	case "control_request":
		c.noteRequest(h)
	case "control_cancel_request":
		delete(c.pending, str(h.RequestID))
		delete(c.asks, str(h.RequestID))
		delete(c.elicits, str(h.RequestID))
	case "control_response":
		if consumed, extra := c.ownResponse(h.Response); consumed {
			return append(out, extra...)
		}
	case "system":
		switch str(h.Subtype) {
		case "init":
			c.state.ClaudeID = str(h.SessionID)
			if m := str(h.Model); m != "" {
				c.state.ModelID = m
			}
			if m := str(h.PermissionMode); m != "" {
				c.state.Mode = m
			}
		case "status":
			if m := str(h.PermissionMode); m != "" {
				c.state.Mode = m
			}
		}
	case "result":
		out = append(append(out, line...), '\n')
		return c.appendState(out)
	case "user", "assistant":
		if bytes.Contains(line, []byte("image")) || bytes.Contains(line, []byte("document")) {
			var names func() []string
			if string(h.IsReplay) == "true" {
				names = c.popNames
			}
			if b, ok := stripAttachments(line, names); ok {
				return append(append(out, b...), '\n')
			}
		}
	}
	return append(append(out, line...), '\n')
}

// noteRequest keeps the input of a can_use_tool request, so that an answer
// of the user can allow exactly the call that Claude asked for.
func (c *chat) noteRequest(h lineHead) {
	var r struct {
		Subtype  string          `json:"subtype"`
		ToolName string          `json:"tool_name"`
		Input    json.RawMessage `json:"input"`
	}
	id := str(h.RequestID)
	if json.Unmarshal(h.Request, &r) != nil || id == "" {
		return
	}
	if r.Subtype == "elicitation" {
		c.noteElicit(id, h.Request)
		return
	}
	if r.Subtype != "can_use_tool" {
		return
	}
	if len(c.pending)+len(c.elicits) >= chatPendingMax {
		return // Claude waits for an answer that the user cannot give; interrupt ends it
	}
	in := r.Input
	if len(in) == 0 || string(in) == "null" {
		in = json.RawMessage(`{}`)
	}
	c.pending[id] = in
	if r.ToolName == "AskUserQuestion" {
		c.asks[id] = true
	}
}

// popNames takes the oldest names of the FIFO, for the images of one replay
// line.
func (c *chat) popNames() []string {
	if len(c.names) == 0 {
		return nil
	}
	n := c.names[0]
	c.names = c.names[1:]
	return n
}

// ownResponse handles the answer to a control request of the guest. It
// reports whether the line is consumed, and the lines that replace it.
func (c *chat) ownResponse(raw json.RawMessage) (bool, []byte) {
	var r struct {
		Subtype   string          `json:"subtype"`
		RequestID string          `json:"request_id"`
		Error     string          `json:"error"`
		Model     json.RawMessage `json:"model"`
		Response  json.RawMessage `json:"response"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return false, nil
	}
	req, ok := c.own[r.RequestID]
	if !ok {
		return false, nil
	}
	delete(c.own, r.RequestID)
	if req.done != nil {
		res := ownResult{body: r.Response}
		if r.Subtype != "success" {
			msg := r.Error
			if msg == "" {
				msg = "failed"
			}
			res.err = errors.New(cutUTF8(msg, chatErrMax))
		}
		req.done <- res // buffered, and each request has one answer
		return true, nil
	}
	if r.Subtype != "success" {
		if req.op == "model" {
			if m := str(r.Model); m != "" {
				c.state.ModelID = m
			}
		}
		msg := r.Error
		if msg == "" {
			msg = "failed"
		}
		return true, appendJSONLine(nil, map[string]any{"type": "jad_error", "op": req.op, "error": cutUTF8(msg, chatErrMax)})
	}
	switch req.op {
	case "init":
		c.noteInit(r.Response)
		if c.claude != "" { // setupMCP ran: a chat of a session, not of a test
			go c.afterInit()
		}
		return true, nil
	case "settings":
		var s struct {
			Applied struct {
				Model              string `json:"model"`
				Effort             string `json:"effort"`
				Ultracode          bool   `json:"ultracode"`
				UltracodeAvailable bool   `json:"ultracodeAvailable"`
			} `json:"applied"`
			Effective struct {
				SpinnerVerbs struct {
					Mode  string   `json:"mode"`
					Verbs []string `json:"verbs"`
				} `json:"spinnerVerbs"`
			} `json:"effective"`
		}
		_ = json.Unmarshal(r.Response, &s) // a field of another type stays zero
		if s.Applied.Model != "" {
			c.state.ModelID = s.Applied.Model
		}
		if s.Applied.Effort != "" {
			c.state.Effort = s.Applied.Effort
		}
		c.state.Ultracode = s.Applied.Ultracode
		c.state.UltracodeAvailable = s.Applied.UltracodeAvailable
		c.state.SpinnerMode, c.state.SpinnerVerbs = spinnerVerbs(s.Effective.SpinnerVerbs.Mode, s.Effective.SpinnerVerbs.Verbs)
	case "mode":
		c.state.Mode = req.value
	case "model":
		c.state.Model = req.value
		var m struct {
			Model string `json:"model"`
		}
		if json.Unmarshal(r.Response, &m) == nil && m.Model != "" {
			c.state.ModelID = m.Model
		}
	case "effort":
		c.state.Effort = req.value
	case "ultracode":
		c.state.Ultracode = req.on
	default: // interrupt
		return true, nil
	}
	return true, c.appendState(nil)
}

// spinnerVerbs checks the spinnerVerbs setting of claude: the words of the
// working line, to append to the words of the view or to replace them. It
// returns "" and nil if no word is usable.
func spinnerVerbs(mode string, verbs []string) (string, []string) {
	var out []string
	for _, v := range verbs {
		v = strings.TrimSpace(v)
		if v == "" || len(v) > chatVerbMax || !utf8.ValidString(v) || slices.Contains(out, v) {
			continue
		}
		out = append(out, v)
		if len(out) == chatVerbsMax {
			break
		}
	}
	if len(out) == 0 {
		return "", nil
	}
	if mode != "replace" {
		mode = "append"
	}
	return mode, out
}

// noteInit keeps the model list, the mode, the version and the plan of the
// answer to initialize. It keeps no email and no organization.
func (c *chat) noteInit(raw json.RawMessage) {
	var r struct {
		Models []struct {
			Value            string   `json:"value"`
			ResolvedModel    string   `json:"resolvedModel"`
			DisplayName      string   `json:"displayName"`
			Description      string   `json:"description"`
			SupportsEffort   bool     `json:"supportsEffort"`
			EffortLevels     []string `json:"supportedEffortLevels"`
			SupportsAutoMode bool     `json:"supportsAutoMode"`
			Overflow         bool     `json:"overflow"`
		} `json:"models"`
		Mode    string `json:"current_permission_mode"`
		Version string `json:"claude_code_version"`
		Account struct {
			Plan string `json:"subscriptionType"`
		} `json:"account"`
	}
	_ = json.Unmarshal(raw, &r) // a field of another type stays zero
	models := []proto.ChatModelInfo{}
	for _, m := range r.Models {
		if len(models) >= chatModelsMax {
			break
		}
		if !chatModelValue.MatchString(m.Value) {
			continue
		}
		var levels []string
		for _, l := range m.EffortLevels {
			if slices.Contains(chatEfforts, l) && !slices.Contains(levels, l) {
				levels = append(levels, l)
			}
		}
		models = append(models, proto.ChatModelInfo{
			Value: m.Value, ResolvedModel: cutUTF8(m.ResolvedModel, chatStrMax),
			DisplayName: cutUTF8(m.DisplayName, chatStrMax), Description: cutUTF8(m.Description, chatStrMax),
			SupportsEffort: m.SupportsEffort, EffortLevels: levels,
			SupportsAutoMode: m.SupportsAutoMode, Overflow: m.Overflow,
		})
	}
	c.state.Models = models
	c.state.Version = cutUTF8(r.Version, chatStrMax)
	c.state.Plan = cutUTF8(r.Account.Plan, chatStrMax)
	if r.Mode != "" {
		c.state.Mode = r.Mode
	}
}

// appendState appends a jad_state line with the state.
func (c *chat) appendState(out []byte) []byte {
	return appendJSONLine(out, struct {
		Type               string   `json:"type"`
		Mode               string   `json:"mode"`
		Model              string   `json:"model"`
		ModelID            string   `json:"model_id"`
		Effort             string   `json:"effort"`
		Ultracode          bool     `json:"ultracode"`
		UltracodeAvailable bool     `json:"ultracode_available"`
		SpinnerMode        string   `json:"spinner_mode,omitempty"`
		SpinnerVerbs       []string `json:"spinner_verbs,omitempty"`
		Version            string   `json:"version,omitempty"`
		Plan               string   `json:"plan,omitempty"`
	}{"jad_state", c.state.Mode, c.state.Model, c.state.ModelID, c.state.Effort, c.state.Ultracode, c.state.UltracodeAvailable, c.state.SpinnerMode, c.state.SpinnerVerbs, c.state.Version, c.state.Plan})
}

// appendJSONLine appends v as compact JSON and a newline.
func appendJSONLine(out []byte, v any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return out
	}
	return append(out, buf.Bytes()...) // Encode ends with a newline
}

// cutUTF8 cuts s to at most n bytes, at the start of a character.
func cutUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// stripAttachments replaces each image and document block in the content
// of a user or assistant line, and in the content of its tool_result
// blocks, with a jad_attachment block. So no file data reaches the
// replay buffer or the browser. names gives the names of the images of the
// line; it is nil if the line has none. It reports false if nothing changed.
func stripAttachments(line []byte, names func() []string) ([]byte, bool) {
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.UseNumber()
	var m map[string]any
	if dec.Decode(&m) != nil {
		return nil, false
	}
	msg, _ := m["message"].(map[string]any)
	if msg == nil {
		return nil, false
	}
	content, _ := msg["content"].([]any)
	if content == nil {
		return nil, false
	}
	var (
		imgNames []string
		popped   bool
		changed  bool
	)
	nextName := func() string {
		if names == nil {
			return ""
		}
		if !popped {
			imgNames, popped = names(), true
		}
		if len(imgNames) == 0 {
			return ""
		}
		n := imgNames[0]
		imgNames = imgNames[1:]
		return n
	}
	var walk func(blocks []any, deep bool)
	walk = func(blocks []any, deep bool) {
		for i, x := range blocks {
			b, _ := x.(map[string]any)
			if b == nil {
				continue
			}
			switch t, _ := b["type"].(string); t {
			case "image", "document":
				blocks[i] = attachmentBlock(t, b, nextName)
				changed = true
			case "tool_result":
				if deep {
					if inner, ok := b["content"].([]any); ok {
						walk(inner, false)
					}
				}
			}
		}
	}
	walk(content, true)
	if !changed {
		return nil, false
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(m) != nil {
		return nil, false
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), true
}

// attachmentBlock is the small block that stands for an image or document.
func attachmentBlock(kind string, b map[string]any, nextName func() string) map[string]any {
	src, _ := b["source"].(map[string]any)
	mt, _ := src["media_type"].(string)
	data, _ := src["data"].(string)
	size := 0
	switch src["type"] {
	case "base64":
		switch {
		case len(data) >= 2 && data[len(data)-2:] == "==":
			size = len(data)/4*3 - 2
		case len(data) >= 1 && data[len(data)-1] == '=':
			size = len(data)/4*3 - 1
		default:
			size = len(data) / 4 * 3
		}
	case "text":
		size = len(data)
	}
	name := ""
	if kind == "document" {
		name, _ = b["title"].(string)
	} else {
		name = nextName()
	}
	return map[string]any{"type": "jad_attachment", "kind": kind, "name": name, "media_type": mt, "size": size}
}

// Errors of the chat commands.
var (
	ErrChatCmd     = errors.New("chat: bad command")
	ErrChatRequest = errors.New("chat: no open permission request with this id")
)

// withAnswers returns the input of an AskUserQuestion request with the
// answers of the user added. Claude reads answers as question text -> the
// label of the picked option, or the own text of the user; the labels of a
// multiple choice are joined by ", ".
func withAnswers(in json.RawMessage, answers map[string]string) (json.RawMessage, error) {
	if len(answers) > chatAnswersMax {
		return nil, fmt.Errorf("%w: at most %d answers", ErrChatCmd, chatAnswersMax)
	}
	for q, a := range answers {
		if q == "" || len(q) > chatAnswerMax || len(a) > chatAnswerMax {
			return nil, fmt.Errorf("%w: a question and an answer of at most %d bytes", ErrChatCmd, chatAnswerMax)
		}
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(in, &m); err != nil || m == nil {
		return nil, fmt.Errorf("%w: the request has no object input", ErrChatCmd)
	}
	b, err := json.Marshal(answers)
	if err != nil {
		return nil, err
	}
	m["answers"] = b
	return json.Marshal(m)
}

// inputLine returns the stdin line for cmd.
func (c *chat) inputLine(cmd proto.ChatCmd) ([]byte, error) {
	line, _, _, err := c.build(cmd)
	return line, err
}

// build returns the stdin line for cmd, the id of an own control request,
// and the names of the images of a send.
func (c *chat) build(cmd proto.ChatCmd) (line []byte, id string, images []string, err error) {
	switch cmd.Op {
	case proto.ChatSend:
		return c.sendLine(cmd)
	case proto.ChatPerm:
		c.mu.Lock()
		in, ok := c.pending[cmd.Request]
		ask := c.asks[cmd.Request]
		c.mu.Unlock()
		if !ok {
			return nil, "", nil, ErrChatRequest
		}
		// A bad command leaves the request open, for a second try.
		if len(cmd.Answers) > 0 {
			if !ask {
				return nil, "", nil, fmt.Errorf("%w: answers only for AskUserQuestion", ErrChatCmd)
			}
			var err error
			if in, err = withAnswers(in, cmd.Answers); err != nil {
				return nil, "", nil, err
			}
		}
		var r map[string]any
		if cmd.Allow {
			r = map[string]any{"behavior": "allow", "updatedInput": in}
		} else {
			msg := cmd.Message
			if msg == "" {
				msg = "The user declined."
			}
			r = map[string]any{"behavior": "deny", "message": cutUTF8(msg, 4096)}
		}
		line, err = json.Marshal(map[string]any{
			"type":     "control_response",
			"response": map[string]any{"subtype": "success", "request_id": cmd.Request, "response": r},
		})
		if err != nil {
			return nil, "", nil, err
		}
		c.mu.Lock()
		_, ok = c.pending[cmd.Request]
		delete(c.pending, cmd.Request)
		delete(c.asks, cmd.Request)
		c.mu.Unlock()
		if !ok {
			return nil, "", nil, ErrChatRequest // a second answer at the same time
		}
		return line, "", nil, nil
	case proto.ChatElicit:
		line, err = c.elicitLine(cmd)
		return line, "", nil, err
	case proto.ChatInterrupt:
		line, id, err = c.control(ownReq{op: "interrupt"}, map[string]any{"subtype": "interrupt"})
		return line, id, nil, err
	case proto.ChatMode:
		if !chatModes[cmd.Mode] {
			return nil, "", nil, fmt.Errorf("%w: unknown mode", ErrChatCmd)
		}
		line, id, err = c.control(ownReq{op: "mode", value: cmd.Mode}, map[string]any{"subtype": "set_permission_mode", "mode": cmd.Mode})
		return line, id, nil, err
	case proto.ChatModel:
		if len(cmd.Model) == 0 || len(cmd.Model) > 100 {
			return nil, "", nil, fmt.Errorf("%w: model of 1 to 100 bytes", ErrChatCmd)
		}
		c.mu.Lock()
		models := c.state.Models
		c.mu.Unlock()
		if len(models) == 0 {
			return nil, "", nil, fmt.Errorf("%w: the model list is not known yet", ErrChatCmd)
		}
		if !slices.ContainsFunc(models, func(m proto.ChatModelInfo) bool { return m.Value == cmd.Model }) {
			return nil, "", nil, fmt.Errorf("%w: unknown model", ErrChatCmd)
		}
		line, id, err = c.control(ownReq{op: "model", value: cmd.Model}, map[string]any{"subtype": "set_model", "model": cmd.Model})
		return line, id, nil, err
	case proto.ChatEffort:
		if !slices.Contains(chatEfforts, cmd.Effort) {
			return nil, "", nil, fmt.Errorf("%w: unknown effort level", ErrChatCmd)
		}
		line, id, err = c.control(ownReq{op: "effort", value: cmd.Effort},
			map[string]any{"subtype": "apply_flag_settings", "settings": map[string]any{"effortLevel": cmd.Effort}})
		return line, id, nil, err
	case proto.ChatUltracode:
		line, id, err = c.control(ownReq{op: "ultracode", on: cmd.On},
			map[string]any{"subtype": "apply_flag_settings", "settings": map[string]any{"ultracode": cmd.On}})
		return line, id, nil, err
	}
	return nil, "", nil, fmt.Errorf("%w: op %q", ErrChatCmd, cmd.Op)
}

// sendLine builds the user line of a send, with its files as content
// blocks.
func (c *chat) sendLine(cmd proto.ChatCmd) ([]byte, string, []string, error) {
	if len(cmd.Text) > chatTextMax || cmd.Text == "" && len(cmd.Files) == 0 {
		return nil, "", nil, fmt.Errorf("%w: text of 1 to %d bytes", ErrChatCmd, chatTextMax)
	}
	if len(cmd.Files) == 0 {
		line, err := json.Marshal(map[string]any{
			"type":    "user",
			"message": map[string]any{"role": "user", "content": cmd.Text},
		})
		return line, "", nil, err
	}
	if len(cmd.Files) > chatFilesMax {
		return nil, "", nil, fmt.Errorf("%w: at most %d files", ErrChatCmd, chatFilesMax)
	}
	total := 0
	for _, f := range cmd.Files {
		total += len(f.Data)
	}
	if total > chatFilesBytes {
		return nil, "", nil, fmt.Errorf("%w: files of at most %d bytes in total", ErrChatCmd, chatFilesBytes)
	}
	var (
		blocks []any
		images []string
	)
	if cmd.Text != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": cmd.Text})
	}
	for i, f := range cmd.Files {
		if err := checkFile(i+1, f); err != nil {
			return nil, "", nil, err
		}
		b64 := base64.StdEncoding.EncodeToString(f.Data)
		switch f.MediaType {
		case "application/pdf":
			blocks = append(blocks, map[string]any{
				"type":   "document",
				"source": map[string]any{"type": "base64", "media_type": f.MediaType, "data": b64},
				"title":  f.Name,
			})
		case "text/plain":
			blocks = append(blocks, map[string]any{
				"type":   "document",
				"source": map[string]any{"type": "text", "media_type": f.MediaType, "data": string(f.Data)},
				"title":  f.Name,
			})
		default:
			blocks = append(blocks, map[string]any{
				"type":   "image",
				"source": map[string]any{"type": "base64", "media_type": f.MediaType, "data": b64},
			})
			images = append(images, f.Name)
		}
	}
	line, err := json.Marshal(map[string]any{
		"type":    "user",
		"message": map[string]any{"role": "user", "content": blocks},
	})
	return line, "", images, err
}

// checkFile checks the name, the media type and the first bytes of the
// attached file number n. The errors name the number, never the name: the
// daemon writes them to the audit log.
func checkFile(n int, f proto.ChatFile) error {
	if len(f.Data) == 0 {
		return fmt.Errorf("%w: file %d is empty", ErrChatCmd, n)
	}
	if len(f.Name) == 0 || len(f.Name) > chatNameMax || !utf8.ValidString(f.Name) {
		return fmt.Errorf("%w: the name of file %d needs 1 to %d bytes of UTF-8", ErrChatCmd, n, chatNameMax)
	}
	for i := 0; i < len(f.Name); i++ {
		if b := f.Name[i]; b < 0x20 || b == 0x7f || b == '/' || b == '\\' {
			return fmt.Errorf("%w: the name of file %d has a control character, / or \\", ErrChatCmd, n)
		}
	}
	if !chatTypes[f.MediaType] {
		return fmt.Errorf("%w: file %d has an unknown media type", ErrChatCmd, n)
	}
	d := f.Data
	ok := false
	switch f.MediaType {
	case "image/png":
		ok = bytes.HasPrefix(d, []byte("\x89PNG\r\n\x1a\n"))
	case "image/jpeg":
		ok = bytes.HasPrefix(d, []byte{0xff, 0xd8, 0xff})
	case "image/gif":
		ok = bytes.HasPrefix(d, []byte("GIF87a")) || bytes.HasPrefix(d, []byte("GIF89a"))
	case "image/webp":
		ok = len(d) >= 12 && bytes.HasPrefix(d, []byte("RIFF")) && string(d[8:12]) == "WEBP"
	case "application/pdf":
		ok = bytes.HasPrefix(d, []byte("%PDF-"))
	case "text/plain":
		ok = utf8.Valid(d) && bytes.IndexByte(d, 0) < 0
	}
	if !ok {
		return fmt.Errorf("%w: file %d is no %s", ErrChatCmd, n, f.MediaType)
	}
	return nil
}

// control builds a control request of the guest and notes it as open.
func (c *chat) control(r ownReq, req map[string]any) ([]byte, string, error) {
	c.mu.Lock()
	if len(c.own) >= chatOwnMax {
		c.mu.Unlock()
		return nil, "", fmt.Errorf("%w: too many open requests", ErrChatCmd)
	}
	c.nextReq++
	id := "jad-" + strconv.Itoa(c.nextReq)
	c.own[id] = r
	c.mu.Unlock()
	line, err := json.Marshal(map[string]any{"type": "control_request", "request_id": id, "request": req})
	if err != nil {
		c.forget(id)
	}
	return line, id, err
}

// forget drops an own control request that was not written.
func (c *chat) forget(id string) {
	c.mu.Lock()
	delete(c.own, id)
	c.mu.Unlock()
}

func (c *chat) write(line []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, err := c.in.Write(append(line, '\n'))
	return err
}

// do writes the line of cmd to the process.
func (c *chat) do(cmd proto.ChatCmd) error {
	if ok, err := c.mcpDo(cmd); ok {
		return err
	}
	if cmd.Op == proto.ChatBtw {
		return c.btw(cmd)
	}
	line, id, images, err := c.build(cmd)
	if err != nil {
		return err
	}
	if err := c.write(line); err != nil {
		if id != "" {
			c.forget(id)
		}
		return err
	}
	if len(images) > 0 {
		c.mu.Lock()
		if len(c.names) >= chatNamesMax {
			c.names = c.names[1:]
		}
		c.names = append(c.names, images)
		c.mu.Unlock()
	}
	return nil
}

// chatArgv returns the command line of a chat: the program, the chat flags,
// --resume with the id of a past chat, --settings that keeps the servers
// of .mcp.json off (ADR-016), then the other arguments of the daemon.
func chatArgv(argv []string, resume string, gate []string) []string {
	out := append([]string{argv[0]}, chatFlags...)
	if resume != "" {
		out = append(out, "--resume", resume)
	}
	if len(gate) > 0 {
		b, _ := json.Marshal(map[string]any{"disabledMcpjsonServers": gate})
		out = append(out, "--settings", string(b))
	}
	return append(out, argv[1:]...)
}
