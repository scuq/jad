// Package proto is the protocol between the daemon and the guest. A frame is
// a 4-byte big-endian length, one type byte, and the payload. The length
// counts the type byte and the payload.
package proto

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// MaxFrame is the largest frame that Read accepts. Both sides send terminal
// data in chunks far below it, so a larger frame is an error of the peer.
const MaxFrame = 1 << 20

// Type is the kind of a frame.
type Type byte

// The frame types.
const (
	THello Type = 1 // guest to daemon, first frame: Hello as JSON
	TReq   Type = 2 // daemon to guest: Req as JSON
	TResp  Type = 3 // guest to daemon: Resp as JSON
	TEvent Type = 4 // guest to daemon: Event as JSON
	TTerm  Type = 5 // both ways: 4-byte session ID, then terminal bytes
)

// ErrFrameSize reports a frame with a length of zero or above MaxFrame.
var ErrFrameSize = errors.New("proto: frame size out of range")

// Write sends one frame with one call of w.Write.
func Write(w io.Writer, t Type, payload []byte) error {
	if len(payload)+1 > MaxFrame {
		return ErrFrameSize
	}
	buf := make([]byte, 5+len(payload))
	binary.BigEndian.PutUint32(buf, uint32(len(payload)+1))
	buf[4] = byte(t)
	copy(buf[5:], payload)
	_, err := w.Write(buf)
	return err
}

// WriteJSON sends v as the payload of one frame.
func WriteJSON(w io.Writer, t Type, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return Write(w, t, b)
}

// Read returns the next frame.
func Read(r io.Reader) (Type, []byte, error) {
	var head [5]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(head[:4])
	if n == 0 || n > MaxFrame {
		return 0, nil, ErrFrameSize
	}
	payload := make([]byte, n-1)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	return Type(head[4]), payload, nil
}

// Term builds the payload of a TTerm frame.
func Term(session uint32, data []byte) []byte {
	buf := make([]byte, 4+len(data))
	binary.BigEndian.PutUint32(buf, session)
	copy(buf[4:], data)
	return buf
}

// SplitTerm returns the session ID and the terminal bytes of a TTerm payload.
func SplitTerm(payload []byte) (uint32, []byte, error) {
	if len(payload) < 4 {
		return 0, nil, fmt.Errorf("proto: terminal frame of %d bytes", len(payload))
	}
	return binary.BigEndian.Uint32(payload), payload[4:], nil
}

// Hello is the first frame of the guest.
type Hello struct {
	Proto   int    `json:"proto"`
	Version string `json:"version"`
}

// Req is a call from the daemon.
type Req struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Resp is the answer to the Req with the same ID.
type Resp struct {
	ID     uint64          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// Event is a message from the guest that answers no call.
type Event struct {
	Topic string          `json:"topic"`
	Data  json.RawMessage `json:"data,omitempty"`
}

// The methods of the guest.
const (
	MPing          = "ping"
	MSessionStart  = "session.start"  // SessionStart -> SessionInfo
	MSessionList   = "session.list"   // -> []SessionInfo
	MSessionReplay = "session.replay" // SessionRef -> nothing, after the buffer as TTerm frames
	MSessionResize = "session.resize" // SessionResize
	MSessionSignal = "session.signal" // SessionSignal
	MSessionRemove = "session.remove" // SessionRef, for a session that exited
	MChatCmd       = "chat.cmd"       // ChatCmd, for a session of kind chat
	MChatState     = "chat.state"     // SessionRef -> ChatState, for a session of kind chat
	MChatHistory   = "chat.history"   // ChatHistoryReq -> []ChatPast
)

// TopicSessionExit is the topic of the event with a SessionInfo that the
// guest sends when the process of a session ends.
const TopicSessionExit = "session.exit"

// TopicSessionMeta is the topic of the event with a SessionInfo that the
// guest sends when a field other than the exit changes, as the color.
const TopicSessionMeta = "session.meta"

// SessionStart starts a process on a new pseudoterminal.
type SessionStart struct {
	Name string   `json:"name"`
	Kind string   `json:"kind"`
	Argv []string `json:"argv"`
	Env  []string `json:"env,omitempty"` // KEY=VALUE, added to the environment of the guest
	Dir  string   `json:"dir,omitempty"`
	Cols uint16   `json:"cols"`
	Rows uint16   `json:"rows"`
	// Resume is, for kind chat, the id of a past chat to continue (ADR-011).
	Resume string `json:"resume,omitempty"`
}

// SessionInfo describes a session. It never holds the environment, because
// that can hold a secret.
type SessionInfo struct {
	ID       uint32   `json:"id"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Argv     []string `json:"argv"`
	Running  bool     `json:"running"`
	ExitCode int      `json:"exit_code"`
	Started  int64    `json:"started"` // Unix seconds
	Cols     uint16   `json:"cols"`
	Rows     uint16   `json:"rows"`
	Color    string   `json:"color,omitempty"` // the /color of a Claude session
	// Title is the title of the conversation of a Claude session: the
	// /rename of the user, else the title that Claude Code generated.
	Title string `json:"title,omitempty"`
	// Resume is the id of the conversation of an agent session: the Claude
	// session id, or the Codex session id. The daemon starts the session
	// again with it after a restart of the container. Empty until known.
	Resume string `json:"resume,omitempty"`
}

// ChatCmd is one command of the user for a chat session (ADR-010, ADR-011).
// The guest builds the stream-json input from it; nothing else reaches the
// stdin of the chat.
type ChatCmd struct {
	ID      uint32     `json:"id"`
	Op      string     `json:"op"`                // one of the ChatXxx ops below
	Text    string     `json:"text,omitempty"`    // send: the message
	Files   []ChatFile `json:"files,omitempty"`   // send: the attached files
	Request string     `json:"request,omitempty"` // perm: the request_id of the can_use_tool request
	Allow   bool       `json:"allow,omitempty"`   // perm: allow, else deny
	Message string     `json:"message,omitempty"` // perm: the reason of a deny, for Claude
	// Answers of an allow of AskUserQuestion: question text -> answer. The
	// guest adds them to the input; a guest without the field ignores them.
	Answers map[string]string `json:"answers,omitempty"`
	Mode    string            `json:"mode,omitempty"`   // mode: default, acceptEdits, plan or auto
	Model   string            `json:"model,omitempty"`  // model: a value of ChatState.Models
	Effort  string            `json:"effort,omitempty"` // effort: low, medium, high, xhigh or max
	On      bool              `json:"on,omitempty"`     // ultracode, mcp_toggle: on or off
	// Server is the name of an MCP server for the ops mcp_*, as in
	// ChatState.MCP.
	Server string `json:"server,omitempty"`
	URL    string `json:"url,omitempty"` // mcp_callback: the redirect URL of an OAuth sign-in
	// Action and Content answer an elicitation request (ADR-016): accept,
	// decline or cancel, and with accept the values of the form.
	Action  string          `json:"action,omitempty"`
	Content json.RawMessage `json:"content,omitempty"`
	MCP     *ChatMCPAdd     `json:"mcp,omitempty"`    // mcp_add: the new server
	Plugin  string          `json:"plugin,omitempty"` // plugin_install: a name of ChatState.PluginOffers
}

// ChatMCPAdd is an MCP server that the user adds (ADR-016).
type ChatMCPAdd struct {
	Name      string            `json:"name"`
	Scope     string            `json:"scope"`     // local, user or project
	Transport string            `json:"transport"` // stdio, http or sse
	Command   string            `json:"command,omitempty"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	URL       string            `json:"url,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
}

// ChatFile is one file attached to a message. JSON sends Data as base64.
type ChatFile struct {
	Name      string `json:"name"`
	MediaType string `json:"media_type"`
	Data      []byte `json:"data"`
}

// The ops of a ChatCmd.
const (
	ChatSend      = "send"
	ChatPerm      = "perm"
	ChatInterrupt = "interrupt"
	ChatMode      = "mode"
	ChatModel     = "model"
	ChatEffort    = "effort"
	ChatUltracode = "ultracode"
	ChatBtw       = "btw" // Text: a side question that does not go into the conversation

	// MCP and plugins (ADR-016).
	ChatMCPStatus     = "mcp_status"     // ask claude for the server list again
	ChatMCPToggle     = "mcp_toggle"     // Server, On
	ChatMCPReconnect  = "mcp_reconnect"  // Server
	ChatMCPAuth       = "mcp_auth"       // Server: start an OAuth sign-in
	ChatMCPCallback   = "mcp_callback"   // Server, URL: end an OAuth sign-in
	ChatMCPApprove    = "mcp_approve"    // Server: start a server of .mcp.json
	ChatMCPAddOp      = "mcp_add"        // MCP
	ChatMCPRemove     = "mcp_remove"     // Server
	ChatElicit        = "elicit"         // Request, Action, Content
	ChatPluginInstall = "plugin_install" // Plugin
)

// ChatState is what the guest knows of the settings of a chat.
type ChatState struct {
	Mode               string          `json:"mode"`     // "" until known
	Model              string          `json:"model"`    // the value last set with op model; "" if none was set
	ModelID            string          `json:"model_id"` // the resolved model id, as claude-opus-5-5; "" until known
	Effort             string          `json:"effort"`   // "" until known
	Ultracode          bool            `json:"ultracode"`
	UltracodeAvailable bool            `json:"ultracode_available"`
	Models             []ChatModelInfo `json:"models"`              // never null; empty until claude answered initialize
	ClaudeID           string          `json:"claude_id,omitempty"` // the session id of claude, from system/init
	Version            string          `json:"version,omitempty"`   // the version of Claude Code, from initialize
	Plan               string          `json:"plan,omitempty"`      // the subscription of the account, as Claude Max, from initialize
	// The spinnerVerbs setting of claude: the words of the working line.
	SpinnerMode  string   `json:"spinner_mode,omitempty"`  // "append" or "replace"; "" if not set
	SpinnerVerbs []string `json:"spinner_verbs,omitempty"` // nil if not set
	// MCP is the last server list: the servers of claude and the servers
	// of .mcp.json that wait for an approval. nil until known.
	MCP []ChatMCPServer `json:"mcp,omitempty"`
	// PluginOffers are the LSP plugins that the guest offers for the repo.
	PluginOffers []ChatPluginOffer `json:"plugin_offers,omitempty"`
}

// ChatMCPServer is one MCP server of a chat.
type ChatMCPServer struct {
	Name string `json:"name"`
	// Status is connected, pending, failed, needs-auth or disabled, as
	// claude reports it, or needs-approval for a server of .mcp.json that
	// the guest holds back.
	Status    string `json:"status"`
	Scope     string `json:"scope"`               // local, user, project, claudeai, dynamic, plugin, ...
	Transport string `json:"transport,omitempty"` // stdio, http, sse, ...
	// Target is the command line of a server on stdio, or the host of a
	// remote server. A server that waits for approval shows its full URL.
	Target string `json:"target,omitempty"`
	Tools  int    `json:"tools"`
	Error  string `json:"error,omitempty"`
}

// ChatPluginOffer is an LSP plugin that the repo can use.
type ChatPluginOffer struct {
	Name        string `json:"name"`
	Language    string `json:"language"`
	Description string `json:"description,omitempty"`
}

// ChatModelInfo is one model that claude offers (from initialize). The name
// ChatModel is the op.
type ChatModelInfo struct {
	Value            string   `json:"value"`
	ResolvedModel    string   `json:"resolved_model"`
	DisplayName      string   `json:"display_name"`
	Description      string   `json:"description"`
	SupportsEffort   bool     `json:"supports_effort"`
	EffortLevels     []string `json:"effort_levels,omitempty"`
	SupportsAutoMode bool     `json:"supports_auto_mode"`
	Overflow         bool     `json:"overflow,omitempty"`
}

// ChatHistoryReq asks for the past chats of claude in a directory.
type ChatHistoryReq struct {
	Dir string `json:"dir"` // the directory where the sessions start, absolute
}

// ChatPast is one past chat: a transcript of claude.
type ChatPast struct {
	ID      string `json:"id"`               // the claude session id, a lowercase UUID
	Title   string `json:"title"`            // at most 120 characters; never empty
	Created int64  `json:"created"`          // Unix seconds of the first timestamp; 0 if unknown
	Updated int64  `json:"updated"`          // Unix seconds, the mtime of the transcript
	Size    int64  `json:"size"`             // bytes of the transcript
	Branch  string `json:"branch,omitempty"` // gitBranch of the first user line
	Open    uint32 `json:"open,omitempty"`   // the guest session that runs this chat now; 0 for none
}

// SessionRef names one session.
type SessionRef struct {
	ID uint32 `json:"id"`
}

// SessionResize sets the size of the pseudoterminal.
type SessionResize struct {
	ID   uint32 `json:"id"`
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

// SessionSignal sends a signal to the process group of a session.
type SessionSignal struct {
	ID     uint32 `json:"id"`
	Signal int    `json:"signal"`
}

// The calls on req.sock: the container sends one SecretCall as a JSON line,
// and the daemon answers with one SecretReply as a JSON line.
const (
	OpSecretGet     = "secret.get"     // the value, if a grant is in force
	OpSecretRequest = "secret.request" // ask the user for a grant and wait
)

// SecretCall is one call on req.sock.
type SecretCall struct {
	Op   string `json:"op"`
	Name string `json:"name"`
}

// SecretReply answers a SecretCall. Error is empty on success.
type SecretReply struct {
	Value     []byte `json:"value,omitempty"`
	Until     int64  `json:"until,omitempty"` // Unix seconds, 0 for no time limit
	UntilStop bool   `json:"until_stop,omitempty"`
	Error     string `json:"error,omitempty"`
}

// The file methods of the guest. Each path is relative to the work
// directory, with "/" as the separator.
const (
	MFsList  = "fs.list"  // FsPath -> FsList
	MFsRead  = "fs.read"  // FsPath -> FsFile
	MFsWrite = "fs.write" // FsWrite -> FsWritten
)

// TopicFsChange is the topic of the event with an FsChange that the guest
// sends after files in the work directory change.
const TopicFsChange = "fs.change"

// MaxFile is the largest file that fs.read and fs.write take. A file and
// its JSON escapes must fit into one frame.
const MaxFile = 512 << 10

// FsPath names a file or a directory.
type FsPath struct {
	Path string `json:"path"`
}

// FsEntry is one entry of a directory.
type FsEntry struct {
	Name    string `json:"name"`
	Dir     bool   `json:"dir,omitempty"`
	Size    int64  `json:"size"`
	Symlink bool   `json:"symlink,omitempty"`
	// Mtime is the modification time in milliseconds since the Unix epoch.
	Mtime int64 `json:"mtime,omitempty"`
}

// FsList is the content of a directory: directories first, then by name.
type FsList struct {
	Path      string    `json:"path"`
	Entries   []FsEntry `json:"entries"`
	Truncated bool      `json:"truncated,omitempty"`
}

// FsFile is the text of a file and its SHA-256 in hex.
type FsFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Hash    string `json:"hash"`
	Size    int64  `json:"size"`
}

// FsWrite replaces the text of a file. BaseHash is the hash that the editor
// read, or empty for a new file.
type FsWrite struct {
	Path     string `json:"path"`
	Content  string `json:"content"`
	BaseHash string `json:"base_hash"`
}

// FsWritten is the result of a write. If Conflict is true, the file
// changed since the read: nothing was written, and Current is its hash now,
// or empty if the file is gone.
type FsWritten struct {
	Hash     string `json:"hash,omitempty"`
	Conflict bool   `json:"conflict,omitempty"`
	Current  string `json:"current,omitempty"`
}

// FsChange lists the paths that changed. All is true if the guest lost
// track, and each open file must be read again.
type FsChange struct {
	Paths []string `json:"paths,omitempty"`
	All   bool     `json:"all,omitempty"`
}

// The search methods of the guest.
const (
	MFsFiles  = "fs.files"  // nothing -> FsFiles
	MFsSearch = "fs.search" // FsSearch -> FsMatches
)

// FsFiles lists the files of the work directory, without those that
// .gitignore names.
type FsFiles struct {
	Paths     []string `json:"paths"`
	Truncated bool     `json:"truncated,omitempty"`
}

// FsSearch is a text search in the work directory.
type FsSearch struct {
	Query string `json:"query"`
	Regex bool   `json:"regex,omitempty"`
	Case  bool   `json:"case,omitempty"`
}

// FsMatch is one line that matches. Col counts characters from 1.
type FsMatch struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
	Text string `json:"text"`
}

// FsMatches is the result of a search.
type FsMatches struct {
	Matches   []FsMatch `json:"matches"`
	Truncated bool      `json:"truncated,omitempty"`
}

// The git methods of the guest. git runs in the container, never on the
// host.
const (
	MGitStatus = "git.status" // nothing -> GitStatus
	MGitHead   = "git.head"   // FsPath -> GitHead
)

// GitFile is one changed file. Code is M, A, D, R, U (a conflict), or ?
// (not tracked). Staged is true if the index has a change of the file.
type GitFile struct {
	Path   string `json:"path"`
	Code   string `json:"code"`
	Staged bool   `json:"staged,omitempty"`
	Orig   string `json:"orig,omitempty"` // the old path of a rename
}

// GitStatus is the state of the work tree. Repo is false if the work
// directory is no git repository.
type GitStatus struct {
	Repo   bool      `json:"repo"`
	Branch string    `json:"branch,omitempty"`
	Files  []GitFile `json:"files"`
}

// GitHead is the text of a file in the commit HEAD. New is true if HEAD has
// no such file.
type GitHead struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	New     bool   `json:"new,omitempty"`
}

// MFsBytes reads a file of any content, for a preview: FsPath -> FsBytes.
const MFsBytes = "fs.bytes"

// FsBytes is the content of a file as bytes. JSON sends it as base64, so a
// file of MaxFile bytes fits in a frame.
type FsBytes struct {
	Path string `json:"path"`
	Data []byte `json:"data"`
}

// The language server methods and events. A server runs in the container,
// and its JSON-RPC messages pass as they are, without the Content-Length
// header of LSP.
const (
	MLspStart    = "lsp.start" // LspStart -> LspStarted
	MLspSend     = "lsp.send"  // LspMsg -> nothing
	MLspStop     = "lsp.stop"  // LspID -> nothing
	TopicLspMsg  = "lsp.msg"   // LspMsg
	TopicLspExit = "lsp.exit"  // LspExit
)

// MaxLspMsg is the largest message of a language server that passes. A
// frame holds 1 MiB, and JSON escapes some bytes of the message.
const MaxLspMsg = 512 << 10

// LspStart names the language of a server: go, typescript, python, rust,
// or c.
type LspStart struct {
	Lang string `json:"lang"`
}

// LspStarted is a server that runs.
type LspStarted struct {
	ID      uint32 `json:"id"`
	Command string `json:"command"`
}

// LspID names a server.
type LspID struct {
	ID uint32 `json:"id"`
}

// LspMsg is one JSON-RPC message to or from a server.
type LspMsg struct {
	ID   uint32          `json:"id"`
	Data json.RawMessage `json:"data"`
}

// LspExit reports the end of a server.
type LspExit struct {
	ID   uint32 `json:"id"`
	Code int    `json:"code"`
}

// Methods for a file below the home directory of the container. The daemon
// uses them only for the login file of an agent.
const (
	MHomeRead  = "home.read"  // HomeRead -> HomeData
	MHomeWrite = "home.write" // HomeWrite
)

// HomeRead reads a file below the home directory of the container.
type HomeRead struct {
	Path string `json:"path"` // relative to the home directory
}

// HomeData is the content of a file of HomeRead.
type HomeData struct {
	Data    []byte `json:"data,omitempty"`
	Missing bool   `json:"missing,omitempty"`
}

// HomeWrite writes a file below the home directory of the container with
// mode 0600. The guest makes the directories with mode 0700.
type HomeWrite struct {
	Path      string `json:"path"` // relative to the home directory
	Data      []byte `json:"data"`
	IfMissing bool   `json:"if_missing,omitempty"` // keep a file that exists
}

// The port methods and events (ADR-023). The guest reports the TCP ports
// that a process listens on in the container. For a forward, the daemon
// gives a token, and the guest connects the port to the forward socket and
// sends the token as the first line.
const (
	MPortList  = "port.list" // nothing -> []PortInfo
	MPortDial  = "port.dial" // PortDial -> nothing, after the guest connected
	TopicPorts = "ports"     // []PortInfo, after a change
)

// PortTokenLen is the length of the token of a PortDial: 16 random bytes in
// hex.
const PortTokenLen = 32

// PortInfo is a TCP port that a process listens on in the container.
type PortInfo struct {
	Port    int    `json:"port"`
	Addr    string `json:"addr"`              // the listen addresses, as 127.0.0.1,::
	Process string `json:"process,omitempty"` // the command name of the process
}

// PortDial asks the guest to connect a port to the forward socket.
type PortDial struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}
