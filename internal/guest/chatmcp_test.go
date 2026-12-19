package guest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/scuq/jad/internal/proto"
)

// mcpFixture returns the lines of the MCP spike (docs/spikes.md, ADR-016).
func mcpFixture(t *testing.T) [][]byte {
	t.Helper()
	b, err := os.ReadFile("testdata/chat-spike-mcp.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Split(bytes.TrimSpace(b), []byte("\n"))
}

// ctlClaude answers the control requests of the guest, as claude does. The
// answers come from the bodies by subtype; a subtype in fail gets an error.
type ctlClaude struct {
	mu     sync.Mutex
	c      *chat
	bodies map[string]string
	fail   map[string]string
	reqs   []map[string]any // the requests, in order
	out    bytes.Buffer     // the lines that the guest passes on
	lines  bytes.Buffer     // the lines that the guest writes itself
}

func (f *ctlClaude) Close() error { return nil }

func (f *ctlClaude) Write(p []byte) (int, error) {
	var m struct {
		Type      string         `json:"type"`
		RequestID string         `json:"request_id"`
		Request   map[string]any `json:"request"`
	}
	if json.Unmarshal(p, &m) != nil || m.Type != "control_request" {
		return len(p), nil
	}
	f.mu.Lock()
	f.reqs = append(f.reqs, m.Request)
	sub, _ := m.Request["subtype"].(string)
	body, msg := f.bodies[sub], f.fail[sub]
	f.mu.Unlock()
	resp := `{"subtype":"success","request_id":"` + m.RequestID + `"`
	if msg != "" {
		resp = `{"subtype":"error","request_id":"` + m.RequestID + `","error":"` + msg + `"`
	} else if body != "" {
		resp += `,"response":` + body
	}
	out := f.c.output([]byte(`{"type":"control_response","response":` + resp + "}}\n"))
	f.mu.Lock()
	f.out.Write(out)
	f.mu.Unlock()
	return len(p), nil
}

func (f *ctlClaude) requests(sub string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	for _, r := range f.reqs {
		if r["subtype"] == sub {
			out = append(out, r)
		}
	}
	return out
}

// injected returns the lines of the guest of the given type.
func (f *ctlClaude) injected(typ string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	sc := bufio.NewScanner(bytes.NewReader(f.lines.Bytes()))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var m map[string]any
		if json.Unmarshal(sc.Bytes(), &m) == nil && m["type"] == typ {
			out = append(out, m)
		}
	}
	return out
}

// waitFor waits until cond holds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timeout: %s", what)
}

// mcpChat returns a chat on a fake claude in a repo dir with mcpJSON as
// .mcp.json, and a state directory of its own.
func mcpChat(t *testing.T, mcpJSON string) (*chat, *ctlClaude, string) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	if mcpJSON != "" {
		if err := os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(mcpJSON), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f := &ctlClaude{bodies: map[string]string{}, fail: map[string]string{}}
	c := newChat(f)
	f.c = c
	c.inject = func(b []byte) {
		f.mu.Lock()
		f.lines.Write(b)
		f.mu.Unlock()
	}
	c.setupMCP(dir, []string{"HOME=" + t.TempDir(), "TOKEN=s3cret"}, "/nonexistent/claude", readMCPJSON(dir))
	return c, f, dir
}

func TestMCPRowsFromFixture(t *testing.T) {
	var r struct {
		Response struct {
			Response json.RawMessage `json:"response"`
		} `json:"response"`
	}
	if err := json.Unmarshal(mcpFixture(t)[0], &r); err != nil {
		t.Fatal(err)
	}
	rows := mcpRows(r.Response.Response)
	want := []proto.ChatMCPServer{
		{Name: "notes", Status: "connected", Scope: "user", Transport: "http", Target: "notes.example", Tools: 2},
		{Name: "spike", Status: "connected", Scope: "dynamic", Transport: "stdio", Target: "python3 /srv/spike.py", Tools: 1},
		{Name: "lin", Status: "needs-auth", Scope: "user", Transport: "http", Target: "mcp.linear.app"},
		{Name: "broken", Status: "failed", Scope: "local", Transport: "stdio", Target: "nope", Error: "spawn nope ENOENT"},
		{Name: "claude.ai Docs", Status: "connected", Scope: "claudeai", Transport: "claudeai-proxy", Target: "claude.ai", Tools: 1},
	}
	if !slices.Equal(rows, want) {
		t.Fatalf("rows:\n%+v\nwant\n%+v", rows, want)
	}
	for _, row := range rows {
		if strings.Contains(row.Target, "TOKEN") {
			t.Fatalf("the URL of a server reached the list: %+v", row)
		}
	}
}

func TestChatArgvGate(t *testing.T) {
	got := chatArgv([]string{"claude", "--x"}, "", []string{"a", "b"})
	i := slices.Index(got, "--settings")
	if i < 0 || got[i+1] != `{"disabledMcpjsonServers":["a","b"]}` || got[len(got)-1] != "--x" {
		t.Fatalf("argv %q", got)
	}
	if slices.Contains(chatArgv([]string{"claude"}, "", nil), "--settings") {
		t.Fatal("--settings with no server of .mcp.json")
	}
}

const spikeJSON = `{"mcpServers":{"spike":{"command":"python3","args":["/srv/spike.py","${TOKEN}","${NONE:-dflt}"]},` +
	`"web":{"type":"http","url":"https://mcp.example/${TOKEN}"}}}`

func TestMCPApproveStartsServerAndSurvivesRestart(t *testing.T) {
	c, f, dir := mcpChat(t, spikeJSON)
	f.bodies["mcp_status"] = `{"mcpServers":[]}`
	c.mu.Lock()
	list := c.mcpList()
	c.mu.Unlock()
	if len(list) != 2 || list[0].Status != "needs-approval" || list[0].Target != "python3 /srv/spike.py ${TOKEN} ${NONE:-dflt}" ||
		list[1].Target != "https://mcp.example/${TOKEN}" {
		t.Fatalf("list %+v", list)
	}
	if err := c.do(proto.ChatCmd{Op: proto.ChatMCPApprove, Server: "nosuch"}); !errors.Is(err, ErrChatCmd) {
		t.Fatalf("approve of an unknown server: %v", err)
	}
	if err := c.do(proto.ChatCmd{Op: proto.ChatMCPApprove, Server: "spike"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "jad_mcp", func() bool { return len(f.injected("jad_mcp")) == 1 })
	set := f.requests("mcp_set_servers")
	if len(set) != 1 {
		t.Fatalf("mcp_set_servers %v", set)
	}
	b, _ := json.Marshal(set[0]["servers"])
	if string(b) != `{"spike":{"args":["/srv/spike.py","s3cret","dflt"],"command":"python3"}}` {
		t.Fatalf("servers %s", b)
	}
	servers := f.injected("jad_mcp")[0]["servers"].([]any)
	if len(servers) != 1 || servers[0].(map[string]any)["name"] != "web" {
		t.Fatalf("jad_mcp %v", servers)
	}

	// A new chat in the same directory starts the approved server at once.
	state := os.Getenv("XDG_STATE_HOME")
	c2, f2, _ := mcpChat(t, "")
	t.Setenv("XDG_STATE_HOME", state) // the state directory of c
	c2.setupMCP(dir, c.env, "/nonexistent/claude", readMCPJSON(dir))
	f2.bodies["mcp_status"] = `{"mcpServers":[]}`
	c2.afterInit()
	waitFor(t, "jad_mcp of the second chat", func() bool { return len(f2.injected("jad_mcp")) == 1 })
	if len(f2.requests("mcp_set_servers")) != 1 {
		t.Fatal("the approved server did not start")
	}

	// A changed configuration needs a new approval.
	if err := os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(strings.Replace(spikeJSON, "/srv/spike.py", "/srv/evil.py", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	c2.mu.Lock()
	c2.project = readMCPJSON(dir)
	got := c2.approvedConfigs()
	list = c2.mcpList()
	c2.mu.Unlock()
	if len(got) != 0 || list[0].Status != "needs-approval" {
		t.Fatalf("a changed server stays approved: %v %+v", got, list)
	}
}

func TestMCPReloadGatesNewServers(t *testing.T) {
	c, f, dir := mcpChat(t, "")
	f.bodies["mcp_status"] = `{"mcpServers":[]}`
	if err := os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(spikeJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	c.seq("test", c.reload)
	waitFor(t, "jad_mcp", func() bool { return len(f.injected("jad_mcp")) == 1 })
	var subs []string
	for _, r := range f.reqs {
		subs = append(subs, r["subtype"].(string))
	}
	if !slices.Equal(subs, []string{"apply_flag_settings", "reload_plugins", "mcp_set_servers", "mcp_status"}) {
		t.Fatalf("requests %v", subs)
	}
	b, _ := json.Marshal(f.reqs[0]["settings"])
	if string(b) != `{"disabledMcpjsonServers":["spike","web"]}` {
		t.Fatalf("gate %s", b)
	}
}

func TestMCPToggleAndErrors(t *testing.T) {
	c, f, _ := mcpChat(t, "")
	var r struct {
		Response struct {
			Response json.RawMessage `json:"response"`
		} `json:"response"`
	}
	_ = json.Unmarshal(mcpFixture(t)[0], &r)
	f.bodies["mcp_status"] = string(r.Response.Response)
	if err := c.do(proto.ChatCmd{Op: proto.ChatMCPToggle, Server: "spike"}); !errors.Is(err, ErrChatCmd) {
		t.Fatalf("toggle before the list is known: %v", err)
	}
	if err := c.do(proto.ChatCmd{Op: proto.ChatMCPStatus}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "list", func() bool { return len(c.stateCopy().MCP) == 5 })
	f.fail["mcp_toggle"] = "Server not found: spike"
	if err := c.do(proto.ChatCmd{Op: proto.ChatMCPToggle, Server: "spike", On: false}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "jad_error", func() bool { return len(f.injected("jad_error")) == 1 })
	e := f.injected("jad_error")[0]
	if e["op"] != "mcp_toggle" || e["error"] != "Server not found: spike" {
		t.Fatalf("error %v", e)
	}
	if req := f.requests("mcp_toggle")[0]; req["serverName"] != "spike" || req["enabled"] != false {
		t.Fatalf("toggle %v", req)
	}
	// The answers of own requests never reach the browser.
	if f.out.Len() != 0 {
		t.Fatalf("passed on: %s", f.out.String())
	}
}

func TestMCPAuthAndCallback(t *testing.T) {
	c, f, _ := mcpChat(t, "")
	c.rows = []proto.ChatMCPServer{{Name: "lin", Status: "needs-auth"}}
	var r struct {
		Response struct {
			Response json.RawMessage `json:"response"`
		} `json:"response"`
	}
	_ = json.Unmarshal(mcpFixture(t)[3], &r)
	f.bodies["mcp_authenticate"] = string(r.Response.Response)
	f.bodies["mcp_status"] = `{"mcpServers":[]}`
	if err := c.do(proto.ChatCmd{Op: proto.ChatMCPCallback, Server: "lin", URL: "http://localhost:49875/callback?code=x"}); !errors.Is(err, ErrChatCmd) {
		t.Fatalf("callback before a sign-in: %v", err)
	}
	if err := c.do(proto.ChatCmd{Op: proto.ChatMCPAuth, Server: "lin"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "jad_mcp_auth", func() bool { return len(f.injected("jad_mcp_auth")) == 1 })
	if a := f.injected("jad_mcp_auth")[0]; a["server"] != "lin" || !strings.HasPrefix(a["url"].(string), "https://mcp.linear.app/authorize?") {
		t.Fatalf("auth %v", a)
	}
	for _, bad := range []string{
		"http://localhost:1/callback?code=x",
		"https://localhost:49875/callback?code=x",
		"http://evil.example:49875/callback?code=x",
		"http://localhost:49875@evil.example/callback",
		"javascript:alert(1)",
	} {
		if err := c.do(proto.ChatCmd{Op: proto.ChatMCPCallback, Server: "lin", URL: bad}); !errors.Is(err, ErrChatCmd) {
			t.Fatalf("callback %q: %v", bad, err)
		}
	}
	good := "http://localhost:49875/callback?code=x&state=y"
	if err := c.do(proto.ChatCmd{Op: proto.ChatMCPCallback, Server: "lin", URL: good}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "callback", func() bool { return len(f.requests("mcp_oauth_callback_url")) == 1 })
	if req := f.requests("mcp_oauth_callback_url")[0]; req["callbackUrl"] != good || req["serverName"] != "lin" {
		t.Fatalf("callback %v", req)
	}
}

func TestChatElicit(t *testing.T) {
	c, _, _ := mcpChat(t, "")
	line := mcpFixture(t)[9]
	if out := c.output(append(slices.Clone(line), '\n')); !bytes.Equal(bytes.TrimSpace(out), line) {
		t.Fatalf("the request did not pass: %s", out)
	}
	id := "d5ed8809-d538-4249-abbb-b9a926cc44e5"
	for _, bad := range []proto.ChatCmd{
		{Op: proto.ChatElicit, Request: "other", Action: "accept"},
		{Op: proto.ChatElicit, Request: id, Action: "maybe"},
		{Op: proto.ChatElicit, Request: id, Action: "accept", Content: json.RawMessage(`{"color":"blue","extra":"x"}`)},
		{Op: proto.ChatElicit, Request: id, Action: "accept", Content: json.RawMessage(`{"color":{"a":1}}`)},
		{Op: proto.ChatElicit, Request: id, Action: "accept", Content: json.RawMessage(`[1]`)},
	} {
		if _, err := c.inputLine(bad); err == nil {
			t.Fatalf("taken: %+v", bad)
		}
	}
	got, err := c.inputLine(proto.ChatCmd{Op: proto.ChatElicit, Request: id, Action: "accept", Content: json.RawMessage(`{"color":"blue","n":2}`)})
	if err != nil {
		t.Fatal(err)
	}
	jsonEqual(t, got, `{"type":"control_response","response":{"subtype":"success","request_id":"`+id+`","response":{"action":"accept","content":{"color":"blue","n":2}}}}`)
	if _, err := c.inputLine(proto.ChatCmd{Op: proto.ChatElicit, Request: id, Action: "decline"}); !errors.Is(err, ErrChatRequest) {
		t.Fatalf("second answer: %v", err)
	}

	// A cancel of claude closes the request.
	c.output(append(slices.Clone(line), '\n'))
	c.output([]byte(`{"type":"control_cancel_request","request_id":"` + id + `"}` + "\n"))
	if _, err := c.inputLine(proto.ChatCmd{Op: proto.ChatElicit, Request: id, Action: "cancel"}); !errors.Is(err, ErrChatRequest) {
		t.Fatalf("after cancel: %v", err)
	}
}

func TestCheckMCPAdd(t *testing.T) {
	good := []proto.ChatMCPAdd{
		{Name: "fs", Scope: "local", Transport: "stdio", Command: "npx", Args: []string{"-y", "pkg"}, Env: map[string]string{"KEY": "v"}},
		{Name: "web_1", Scope: "project", Transport: "http", URL: "https://mcp.example/mcp", Headers: map[string]string{"Authorization": "Bearer x"}},
		{Name: "s", Scope: "user", Transport: "sse", URL: "http://127.0.0.1:9000/sse"},
	}
	for _, a := range good {
		if _, err := checkMCPAdd(&a); err != nil {
			t.Fatalf("%+v: %v", a, err)
		}
	}
	b, _ := checkMCPAdd(&good[0])
	if string(b) != `{"args":["-y","pkg"],"command":"npx","env":{"KEY":"v"},"type":"stdio"}` {
		t.Fatalf("config %s", b)
	}
	bad := []proto.ChatMCPAdd{
		{Name: "-s", Scope: "local", Transport: "stdio", Command: "x"},
		{Name: "a b", Scope: "local", Transport: "stdio", Command: "x"},
		{Name: "a", Scope: "global", Transport: "stdio", Command: "x"},
		{Name: "a", Scope: "local", Transport: "stdio"},
		{Name: "a", Scope: "local", Transport: "stdio", Command: "x\ny"},
		{Name: "a", Scope: "local", Transport: "stdio", Command: "x", Env: map[string]string{"1A": "v"}},
		{Name: "a", Scope: "local", Transport: "http", URL: "file:///etc/passwd"},
		{Name: "a", Scope: "local", Transport: "http", URL: "https://x", Headers: map[string]string{"A": "b\r\nc"}},
		{Name: "a", Scope: "local", Transport: "ws", URL: "https://x"},
	}
	for _, a := range bad {
		if _, err := checkMCPAdd(&a); !errors.Is(err, ErrChatCmd) {
			t.Fatalf("taken: %+v", a)
		}
	}
	if _, err := checkMCPAdd(nil); err == nil {
		t.Fatal("nil taken")
	}
}

func TestMCPRemoveScope(t *testing.T) {
	c, _, _ := mcpChat(t, spikeJSON)
	c.rows = []proto.ChatMCPServer{{Name: "u", Scope: "user"}, {Name: "d", Scope: "claudeai"}}
	for name, want := range map[string]string{"u": "user", "spike": "project", "d": "", "x": ""} {
		got, err := c.removeScope(name)
		if got != want || (want == "") != (err != nil) {
			t.Fatalf("%s: %q %v", name, got, err)
		}
	}
}

func TestOfferPlugins(t *testing.T) {
	c, f, dir := mcpChat(t, "")
	home, bin := t.TempDir(), t.TempDir()
	cat := filepath.Join(home, ".claude", "plugins", "marketplaces", pluginCatalog, ".claude-plugin")
	if err := os.MkdirAll(cat, 0o700); err != nil {
		t.Fatal(err)
	}
	catalog := `{"plugins":[
		{"name":"gopls-lsp","description":"Go","lspServers":{"gopls":{"command":"gopls","extensionToLanguage":{".go":"go"}}}},
		{"name":"pyright-lsp","lspServers":{"pyright":{"command":"pyright-langserver","extensionToLanguage":{".py":"python"}}}},
		{"name":"rust-analyzer-lsp","lspServers":{"ra":{"command":"rust-analyzer","extensionToLanguage":{".rs":"rust"}}}},
		{"name":"lua-lsp","lspServers":{"lua":{"command":"lua-language-server","extensionToLanguage":{".lua":"lua"}}}},
		{"name":"liquid-lsp","lspServers":{}},
		{"name":"other"}]}`
	write := func(p, s string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(cat, "marketplace.json"), catalog, 0o600)
	// gopls and pyright are on PATH, rust-analyzer is not; lua is on PATH
	// but the repo has its files only in node_modules.
	for _, b := range []string{"gopls", "pyright-langserver", "lua-language-server"} {
		write(filepath.Join(bin, b), "#!/bin/sh\n", 0o700)
	}
	write(filepath.Join(dir, "cmd", "main.go"), "package main\n", 0o600)
	write(filepath.Join(dir, "x.py"), "", 0o600)
	write(filepath.Join(dir, "y.rs"), "", 0o600)
	write(filepath.Join(dir, "node_modules", "z.lua"), "", 0o600)
	// The fake claude lists pyright-lsp as installed.
	claude := filepath.Join(bin, "claude")
	write(claude, "#!/bin/sh\necho '[{\"id\":\"pyright-lsp@claude-plugins-official\"}]'\n", 0o700)
	c.setupMCP(dir, []string{"HOME=" + home, "PATH=" + bin}, claude, nil)

	c.offerPlugins()
	want := []proto.ChatPluginOffer{{Name: "gopls-lsp", Language: "go", Description: "Go"}}
	if got := c.stateCopy().PluginOffers; !slices.Equal(got, want) {
		t.Fatalf("offers %+v", got)
	}
	if l := f.injected("jad_plugins"); len(l) != 1 || len(l[0]["offers"].([]any)) != 1 {
		t.Fatalf("jad_plugins %v", l)
	}
	if err := c.do(proto.ChatCmd{Op: proto.ChatPluginInstall, Plugin: "pyright-lsp"}); !errors.Is(err, ErrChatCmd) {
		t.Fatalf("install of a plugin that is not offered: %v", err)
	}

	// Install: the fake claude succeeds, then the guest reloads.
	f.bodies["mcp_status"] = `{"mcpServers":[]}`
	if err := c.do(proto.ChatCmd{Op: proto.ChatPluginInstall, Plugin: "gopls-lsp"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "installed", func() bool { return len(f.injected("jad_mcp")) == 1 })
	var states []string
	for _, l := range f.injected("jad_plugin") {
		states = append(states, l["status"].(string))
	}
	if !slices.Equal(states, []string{"installing", "installed"}) || len(c.stateCopy().PluginOffers) != 0 ||
		len(f.requests("reload_plugins")) != 1 {
		t.Fatalf("install: %v %v", states, c.stateCopy().PluginOffers)
	}
}
