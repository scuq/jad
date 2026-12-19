package guest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/scuq/jad/internal/fsutil"
	"github.com/scuq/jad/internal/proto"
)

// MCP servers and LSP plugins of a chat (ADR-016).

// Limits of the MCP and plugin ops.
const (
	mcpServersMax   = 100              // servers of one list
	mcpFileMax      = 1 << 20          // bytes of .mcp.json
	mcpTargetMax    = 300              // bytes of ChatMCPServer.Target
	mcpCallTimeout  = 60 * time.Second // one control request of a sequence
	mcpCLITimeout   = 30 * time.Second // claude mcp add-json or remove
	pluginTimeout   = 3 * time.Minute  // claude plugin install downloads the plugin
	mcpArgsMax      = 32               // arguments of a new server on stdio
	mcpArgMax       = 1000             // bytes of one argument, command or URL
	mcpPairsMax     = 32               // environment variables or headers of a new server
	elicitMax       = 64 << 10         // bytes of the values of an elicitation answer
	callbackMax     = 4096             // bytes of an OAuth redirect URL
	offersMax       = 10               // offered plugins
	scanEntriesMax  = 20000            // entries of the repo that the offer reads
	scanDepthMax    = 8                // directory levels of the repo that the offer reads
	pluginCatalog   = "claude-plugins-official"
	approvalsFile   = "mcp-approvals.json"
	approvalsDirMax = 1000 // session directories in the approvals file
)

var (
	mcpName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	envName   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
	headerKey = regexp.MustCompile(`^[A-Za-z0-9-]{1,128}$`)
	envRef    = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-([^}]*))?\}`)
	// mcpScopes are the scopes that claude mcp add and remove take.
	mcpScopes = []string{"local", "user", "project"}
	// scanSkip are directories that hold no source of the repo.
	scanSkip = map[string]bool{".git": true, "node_modules": true, "vendor": true, "target": true,
		"dist": true, "build": true, ".venv": true, "venv": true, "__pycache__": true}
)

// elicitReq is an open elicitation request of an MCP server.
type elicitReq struct {
	form  bool            // mode form: the answer has values
	props map[string]bool // the properties of the requested schema
}

// ownResult is the answer to a control request of a sequence.
type ownResult struct {
	err  error
	body json.RawMessage
}

// mcpProject is a server of .mcp.json.
type mcpProject struct {
	config json.RawMessage // canonical JSON
	hash   string
}

// setupMCP keeps what the MCP ops of a chat need. project are the servers
// of .mcp.json that claude starts with all of them disabled.
func (c *chat) setupMCP(dir string, env []string, claude string, project map[string]mcpProject) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dir, c.env, c.claude, c.project = dir, env, claude, project
	c.approved = loadApprovals(dir)
}

// emitLine passes a line of the guest to the session, outside of c.mu.
func (c *chat) emitLine(v any) {
	if c.inject != nil {
		c.inject(appendJSONLine(nil, v))
	}
}

// emitError writes a jad_error line for op.
func (c *chat) emitError(op string, err error) {
	c.emitLine(map[string]any{"type": "jad_error", "op": op, "error": cutUTF8(err.Error(), chatErrMax)})
}

// call writes a control request of the guest and waits for its answer.
func (c *chat) call(op string, req map[string]any) (json.RawMessage, error) {
	done := make(chan ownResult, 1)
	line, id, err := c.control(ownReq{op: op, done: done}, req)
	if err != nil {
		return nil, err
	}
	if err := c.write(line); err != nil {
		c.forget(id)
		return nil, err
	}
	select {
	case r := <-done:
		return r.body, r.err
	case <-time.After(mcpCallTimeout):
		c.forget(id)
		return nil, fmt.Errorf("claude did not answer %s", req["subtype"])
	}
}

// seq runs f in the background, one sequence at a time, and reports its
// error as a jad_error line of op.
func (c *chat) seq(op string, f func() error) {
	go func() {
		c.seqMu.Lock()
		defer c.seqMu.Unlock()
		if err := f(); err != nil {
			c.emitError(op, err)
		}
	}()
}

// afterInit starts the approved servers of .mcp.json, gets the server list
// and looks for plugins to offer. It runs once, after initialize.
func (c *chat) afterInit() {
	c.seq("mcp", func() error {
		c.mu.Lock()
		servers := c.approvedConfigs()
		c.mu.Unlock()
		if len(servers) > 0 {
			if _, err := c.call("mcp_set", map[string]any{"subtype": "mcp_set_servers", "servers": servers}); err != nil {
				return err
			}
		}
		return c.status()
	})
	go c.offerPlugins()
}

// status gets the server list of claude and writes a jad_mcp line.
func (c *chat) status() error {
	body, err := c.call("mcp_status", map[string]any{"subtype": "mcp_status"})
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.rows = mcpRows(body)
	list := c.mcpList()
	c.state.MCP = list
	c.mu.Unlock()
	c.emitLine(map[string]any{"type": "jad_mcp", "servers": list})
	return nil
}

// reload reads .mcp.json again, keeps its new servers off, lets claude
// read its configuration again, and starts the approved servers.
func (c *chat) reload() error {
	project := readMCPJSON(c.dir)
	c.mu.Lock()
	c.project = project
	names := projectNames(project)
	servers := c.approvedConfigs()
	c.mu.Unlock()
	if _, err := c.call("gate", map[string]any{"subtype": "apply_flag_settings",
		"settings": map[string]any{"disabledMcpjsonServers": names}}); err != nil {
		return err
	}
	if _, err := c.call("reload", map[string]any{"subtype": "reload_plugins"}); err != nil {
		return err
	}
	if _, err := c.call("mcp_set", map[string]any{"subtype": "mcp_set_servers", "servers": servers}); err != nil {
		return err
	}
	return c.status()
}

// mcpDo handles the MCP and plugin ops. It checks the command at once and
// runs the work in the background. It reports false for another op.
func (c *chat) mcpDo(cmd proto.ChatCmd) (bool, error) {
	switch cmd.Op {
	case proto.ChatMCPStatus:
		c.seq("mcp", c.status)
	case proto.ChatMCPToggle, proto.ChatMCPReconnect, proto.ChatMCPAuth:
		if err := c.knownServer(cmd.Server, false); err != nil {
			return true, err
		}
		req := map[string]any{"subtype": "mcp_reconnect", "serverName": cmd.Server}
		switch cmd.Op {
		case proto.ChatMCPToggle:
			req = map[string]any{"subtype": "mcp_toggle", "serverName": cmd.Server, "enabled": cmd.On}
		case proto.ChatMCPAuth:
			c.seq("mcp_auth", func() error { return c.auth(cmd.Server) })
			return true, nil
		}
		c.seq(cmd.Op, func() error {
			if _, err := c.call(cmd.Op, req); err != nil {
				return err
			}
			return c.status()
		})
	case proto.ChatMCPCallback:
		if err := c.checkCallback(cmd.Server, cmd.URL); err != nil {
			return true, err
		}
		c.seq("mcp_callback", func() error {
			if _, err := c.call("mcp_callback", map[string]any{"subtype": "mcp_oauth_callback_url",
				"serverName": cmd.Server, "callbackUrl": cmd.URL}); err != nil {
				return err
			}
			c.mu.Lock()
			delete(c.authPorts, cmd.Server)
			c.mu.Unlock()
			return c.status()
		})
	case proto.ChatMCPApprove:
		c.mu.Lock()
		p, ok := c.project[cmd.Server]
		c.mu.Unlock()
		if !ok {
			return true, fmt.Errorf("%w: no server %q in .mcp.json", ErrChatCmd, cmd.Server)
		}
		c.seq("mcp_approve", func() error {
			if err := c.approve(cmd.Server, p.hash); err != nil {
				return err
			}
			c.mu.Lock()
			servers := c.approvedConfigs()
			c.mu.Unlock()
			if _, err := c.call("mcp_set", map[string]any{"subtype": "mcp_set_servers", "servers": servers}); err != nil {
				return err
			}
			return c.status()
		})
	case proto.ChatMCPAddOp:
		config, err := checkMCPAdd(cmd.MCP)
		if err != nil {
			return true, err
		}
		a := *cmd.MCP
		c.seq("mcp_add", func() error { return c.add(a, config) })
	case proto.ChatMCPRemove:
		scope, err := c.removeScope(cmd.Server)
		if err != nil {
			return true, err
		}
		c.seq("mcp_remove", func() error { return c.remove(cmd.Server, scope) })
	case proto.ChatPluginInstall:
		c.mu.Lock()
		ok := slices.ContainsFunc(c.state.PluginOffers, func(o proto.ChatPluginOffer) bool { return o.Name == cmd.Plugin })
		c.mu.Unlock()
		if !ok {
			return true, fmt.Errorf("%w: plugin %q is not offered", ErrChatCmd, cmd.Plugin)
		}
		c.seq("plugin_install", func() error { return c.install(cmd.Plugin) })
	default:
		return false, nil
	}
	return true, nil
}

// knownServer checks that name is in the last server list of claude, or,
// with project, among the servers of .mcp.json.
func (c *chat) knownServer(name string, project bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if slices.ContainsFunc(c.rows, func(r proto.ChatMCPServer) bool { return r.Name == name }) {
		return nil
	}
	if _, ok := c.project[name]; ok && project {
		return nil
	}
	return fmt.Errorf("%w: unknown MCP server", ErrChatCmd)
}

// auth starts the OAuth sign-in of a server. The browser opens the URL;
// the redirect goes to localhost in the guest, so the user pastes it.
func (c *chat) auth(server string) error {
	body, err := c.call("mcp_auth", map[string]any{"subtype": "mcp_authenticate", "serverName": server})
	if err != nil {
		return err
	}
	var r struct {
		AuthURL      string `json:"authUrl"`
		CallbackPort int    `json:"callbackPort"`
	}
	_ = json.Unmarshal(body, &r) // a field of another type stays zero
	if r.AuthURL == "" {
		return c.status() // signed in already
	}
	u, err := url.Parse(r.AuthURL)
	if err != nil || u.Scheme != "https" || len(r.AuthURL) > callbackMax {
		return errors.New("the sign-in URL of the server is not https")
	}
	c.mu.Lock()
	if c.authPorts == nil {
		c.authPorts = map[string]int{}
	}
	c.authPorts[server] = r.CallbackPort
	c.mu.Unlock()
	c.emitLine(map[string]any{"type": "jad_mcp_auth", "server": server, "url": r.AuthURL})
	return nil
}

// checkCallback accepts only the localhost redirect of the open sign-in of
// server.
func (c *chat) checkCallback(server, raw string) error {
	c.mu.Lock()
	port, ok := c.authPorts[server]
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: no sign-in of this server is open", ErrChatCmd)
	}
	u, err := url.Parse(raw)
	if err != nil || len(raw) > callbackMax || u.Scheme != "http" ||
		(u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") || u.Port() != strconv.Itoa(port) {
		return fmt.Errorf("%w: the URL must start with http://localhost:%d/", ErrChatCmd, port)
	}
	return nil
}

// add writes a new server with claude mcp add-json and reloads.
func (c *chat) add(a proto.ChatMCPAdd, config []byte) error {
	if err := c.cli(mcpCLITimeout, "mcp", "add-json", "-s", a.Scope, a.Name, string(config)); err != nil {
		return err
	}
	if a.Scope == "project" {
		// The user wrote this server, so it needs no second approval.
		if p, ok := readMCPJSON(c.dir)[a.Name]; ok {
			if err := c.approve(a.Name, p.hash); err != nil {
				return err
			}
		}
	}
	return c.reload()
}

// removeScope returns the scope in which claude mcp remove finds name.
func (c *chat) removeScope(name string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.project[name]; ok {
		return "project", nil
	}
	for _, r := range c.rows {
		if r.Name == name && slices.Contains(mcpScopes, r.Scope) {
			return r.Scope, nil
		}
	}
	return "", fmt.Errorf("%w: only a server of the scope local, user or project can go", ErrChatCmd)
}

// remove removes a server with claude mcp remove and reloads.
func (c *chat) remove(name, scope string) error {
	if err := c.cli(mcpCLITimeout, "mcp", "remove", "-s", scope, name); err != nil {
		return err
	}
	if scope == "project" {
		if err := c.approve(name, ""); err != nil {
			return err
		}
	}
	return c.reload()
}

// cli runs claude with args in the session directory and environment.
func (c *chat) cli(timeout time.Duration, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.claude, args...)
	cmd.Dir, cmd.Env = c.dir, c.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(bytes.ToValidUTF8(out, nil)))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("claude %s %s: %s", args[0], args[1], cutUTF8(msg, chatErrMax))
	}
	return nil
}

// approve keeps the approval of a server of .mcp.json with the hash of its
// configuration. An empty hash drops the approval.
func (c *chat) approve(name, hash string) error {
	c.mu.Lock()
	if hash == "" {
		delete(c.approved, name)
	} else {
		c.approved[name] = hash
	}
	approved := cloneMap(c.approved)
	c.mu.Unlock()
	return saveApprovals(c.dir, approved)
}

func cloneMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// approvedConfigs returns the configuration of each approved server of
// .mcp.json whose configuration did not change, with ${VAR} expanded. The
// caller holds c.mu.
func (c *chat) approvedConfigs() map[string]any {
	out := map[string]any{}
	for name, p := range c.project {
		if h, ok := c.approved[name]; !ok || h != p.hash {
			continue
		}
		var v any
		if json.Unmarshal(p.config, &v) == nil {
			out[name] = expandEnv(v, c.env)
		}
	}
	return out
}

// mcpList merges the servers of claude with the servers of .mcp.json that
// wait for an approval. The caller holds c.mu.
func (c *chat) mcpList() []proto.ChatMCPServer {
	list := []proto.ChatMCPServer{}
	seen := map[string]bool{}
	for _, r := range c.rows {
		if _, ok := c.project[r.Name]; ok && r.Scope == "dynamic" {
			r.Scope = "project"
		}
		seen[r.Name] = true
		list = append(list, r)
	}
	for _, name := range projectNames(c.project) {
		p := c.project[name]
		if seen[name] || c.approved[name] == p.hash {
			continue
		}
		var cfg mcpConfig
		_ = json.Unmarshal(p.config, &cfg) // a field of another type stays empty
		row := proto.ChatMCPServer{Name: name, Status: "needs-approval", Scope: "project", Transport: cfg.transport()}
		if cfg.URL != "" {
			row.Target = cutUTF8(cfg.URL, mcpTargetMax)
		} else {
			row.Target = cfg.commandLine()
		}
		list = append(list, row)
		if len(list) >= mcpServersMax {
			break
		}
	}
	return list
}

// mcpConfig holds the fields of a server configuration that the list shows.
type mcpConfig struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	URL     string   `json:"url"`
}

func (m mcpConfig) transport() string {
	if m.Type != "" {
		return cutUTF8(m.Type, 20)
	}
	if m.URL != "" {
		return "http"
	}
	return "stdio"
}

func (m mcpConfig) commandLine() string {
	return cutUTF8(strings.Join(append([]string{m.Command}, m.Args...), " "), mcpTargetMax)
}

// mcpRows reads the answer to mcp_status. It keeps the host of a remote
// server, never its URL, which can hold a token.
func mcpRows(body json.RawMessage) []proto.ChatMCPServer {
	var r struct {
		Servers []struct {
			Name      string            `json:"name"`
			Status    string            `json:"status"`
			Scope     string            `json:"scope"`
			Transport string            `json:"transport"`
			URLHost   string            `json:"urlHost"`
			Error     string            `json:"error"`
			Config    mcpConfig         `json:"config"`
			Tools     []json.RawMessage `json:"tools"`
		} `json:"mcpServers"`
	}
	_ = json.Unmarshal(body, &r) // a field of another type stays zero
	rows := []proto.ChatMCPServer{}
	for _, s := range r.Servers {
		if s.Name == "" || len(rows) >= mcpServersMax {
			continue
		}
		row := proto.ChatMCPServer{
			Name: cutUTF8(s.Name, chatStrMax), Status: cutUTF8(s.Status, 30), Scope: cutUTF8(s.Scope, 30),
			Transport: cutUTF8(s.Transport, 30), Tools: len(s.Tools), Error: cutUTF8(s.Error, chatErrMax),
		}
		switch {
		case s.Transport == "claudeai-proxy":
			row.Target = "claude.ai"
		case s.Config.Command != "":
			row.Target = s.Config.commandLine()
		case s.URLHost != "":
			row.Target = cutUTF8(s.URLHost, mcpTargetMax)
		case s.Config.URL != "":
			if u, err := url.Parse(s.Config.URL); err == nil {
				row.Target = cutUTF8(u.Host, mcpTargetMax)
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// readMCPJSON reads the servers of .mcp.json in dir. A missing or bad file
// gives none.
func readMCPJSON(dir string) map[string]mcpProject {
	out := map[string]mcpProject{}
	if dir == "" {
		return out
	}
	f, err := os.Open(filepath.Join(dir, ".mcp.json"))
	if err != nil {
		return out
	}
	defer f.Close()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(io.LimitReader(f, mcpFileMax+1)); err != nil || buf.Len() > mcpFileMax {
		return out
	}
	var file struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if json.Unmarshal(buf.Bytes(), &file) != nil {
		return out
	}
	for name, raw := range file.Servers {
		var v any
		if json.Unmarshal(raw, &v) != nil {
			continue
		}
		canon, err := json.Marshal(v) // map keys come out sorted
		if err != nil {
			continue
		}
		sum := sha256.Sum256(canon)
		out[name] = mcpProject{config: canon, hash: hex.EncodeToString(sum[:])}
	}
	return out
}

// projectNames returns the names of the servers of .mcp.json, sorted.
func projectNames(project map[string]mcpProject) []string {
	names := make([]string, 0, len(project))
	for n := range project {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// expandEnv replaces ${VAR} and ${VAR:-default} in each string of v, as
// claude does for .mcp.json. A missing variable gives its default or "".
func expandEnv(v any, env []string) any {
	switch t := v.(type) {
	case string:
		return envRef.ReplaceAllStringFunc(t, func(m string) string {
			sub := envRef.FindStringSubmatch(m)
			if val, ok := lookupEnv(env, sub[1]); ok {
				return val
			}
			return sub[2]
		})
	case []any:
		for i := range t {
			t[i] = expandEnv(t[i], env)
		}
	case map[string]any:
		for k := range t {
			t[k] = expandEnv(t[k], env)
		}
	}
	return v
}

// lookupEnv finds the last value of key in env.
func lookupEnv(env []string, key string) (string, bool) {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], key+"="); ok {
			return v, true
		}
	}
	return "", false
}

// checkMCPAdd checks a new server and returns its configuration as JSON.
func checkMCPAdd(a *proto.ChatMCPAdd) ([]byte, error) {
	if a == nil {
		return nil, fmt.Errorf("%w: no server", ErrChatCmd)
	}
	bad := func(msg string) ([]byte, error) { return nil, fmt.Errorf("%w: %s", ErrChatCmd, msg) }
	if !mcpName.MatchString(a.Name) {
		return bad("the name needs 1 to 64 letters, digits, - or _, and starts with a letter or digit")
	}
	if !slices.Contains(mcpScopes, a.Scope) {
		return bad("the scope is local, user or project")
	}
	text := func(s string) bool {
		return s != "" && len(s) <= mcpArgMax && utf8.ValidString(s) && !strings.ContainsAny(s, "\x00\n\r")
	}
	config := map[string]any{"type": a.Transport}
	switch a.Transport {
	case "stdio":
		if !text(a.Command) {
			return bad("a server on stdio needs a command of 1 to 1000 bytes")
		}
		if len(a.Args) > mcpArgsMax {
			return bad("at most 32 arguments")
		}
		for _, s := range a.Args {
			if len(s) > mcpArgMax || !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
				return bad("an argument has at most 1000 bytes of UTF-8")
			}
		}
		if len(a.Env) > mcpPairsMax {
			return bad("at most 32 environment variables")
		}
		for k, v := range a.Env {
			if !envName.MatchString(k) || len(v) > mcpArgMax || strings.ContainsRune(v, 0) {
				return bad("a bad environment variable")
			}
		}
		config["command"] = a.Command
		config["args"] = append([]string{}, a.Args...)
		if len(a.Env) > 0 {
			config["env"] = a.Env
		}
	case "http", "sse":
		u, err := url.Parse(a.URL)
		if !text(a.URL) || err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return bad("a remote server needs an http or https URL")
		}
		if len(a.Headers) > mcpPairsMax {
			return bad("at most 32 headers")
		}
		for k, v := range a.Headers {
			if !headerKey.MatchString(k) || len(v) > mcpArgMax || strings.ContainsAny(v, "\x00\n\r") {
				return bad("a bad header")
			}
		}
		config["url"] = a.URL
		if len(a.Headers) > 0 {
			config["headers"] = a.Headers
		}
	default:
		return bad("the transport is stdio, http or sse")
	}
	return json.Marshal(config)
}

// noteElicit keeps an elicitation request, so that the answer of the user
// can only fill the properties that the server asked for.
func (c *chat) noteElicit(id string, raw json.RawMessage) {
	var r struct {
		Mode   string `json:"mode"`
		Schema struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"requested_schema"`
	}
	if json.Unmarshal(raw, &r) != nil || len(c.pending)+len(c.elicits) >= chatPendingMax {
		return
	}
	props := map[string]bool{}
	for k := range r.Schema.Properties {
		props[k] = true
	}
	c.elicits[id] = elicitReq{form: r.Mode != "url", props: props}
}

// elicitLine builds the answer to an elicitation request.
func (c *chat) elicitLine(cmd proto.ChatCmd) ([]byte, error) {
	c.mu.Lock()
	req, ok := c.elicits[cmd.Request]
	c.mu.Unlock()
	if !ok {
		return nil, ErrChatRequest
	}
	resp := map[string]any{"action": cmd.Action}
	switch cmd.Action {
	case "accept":
		if req.form {
			if len(cmd.Content) > elicitMax {
				return nil, fmt.Errorf("%w: the values have more than %d bytes", ErrChatCmd, elicitMax)
			}
			var values map[string]any
			if json.Unmarshal(cmd.Content, &values) != nil {
				return nil, fmt.Errorf("%w: the values are no object", ErrChatCmd)
			}
			for k, v := range values {
				if !req.props[k] || !elicitValue(v) {
					return nil, fmt.Errorf("%w: a value that the server did not ask for", ErrChatCmd)
				}
			}
			resp["content"] = values
		}
	case "decline", "cancel":
	default:
		return nil, fmt.Errorf("%w: the action is accept, decline or cancel", ErrChatCmd)
	}
	line, err := json.Marshal(map[string]any{
		"type":     "control_response",
		"response": map[string]any{"subtype": "success", "request_id": cmd.Request, "response": resp},
	})
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	_, ok = c.elicits[cmd.Request]
	delete(c.elicits, cmd.Request)
	c.mu.Unlock()
	if !ok {
		return nil, ErrChatRequest // a second answer at the same time
	}
	return line, nil
}

// elicitValue reports whether v is a value that a form of MCP takes: a
// string, a number, a boolean, or a list of strings.
func elicitValue(v any) bool {
	switch t := v.(type) {
	case string, float64, bool:
		return true
	case []any:
		for _, x := range t {
			if _, ok := x.(string); !ok {
				return false
			}
		}
		return true
	}
	return false
}

// offerPlugins finds the LSP plugins of the official catalog that the repo
// can use: a file of the repo has one of their extensions, their command is
// on PATH, and they are not installed.
func (c *chat) offerPlugins() {
	c.mu.Lock()
	dir, env := c.dir, c.env
	c.mu.Unlock()
	home, _ := lookupEnv(env, "HOME")
	if home == "" || dir == "" {
		return
	}
	catalog := readCatalog(filepath.Join(home, ".claude", "plugins", "marketplaces", pluginCatalog, ".claude-plugin", "marketplace.json"))
	if len(catalog) == 0 {
		return
	}
	installed, err := c.installedPlugins()
	if err != nil {
		return
	}
	exts := repoExtensions(dir)
	path, _ := lookupEnv(env, "PATH")
	var offers []proto.ChatPluginOffer
	for _, p := range catalog {
		if installed[p.name] {
			continue
		}
		for _, s := range p.servers {
			lang := ""
			for ext, l := range s.exts {
				if exts[ext] {
					lang = l
					break
				}
			}
			if lang != "" && onPath(path, s.command) {
				offers = append(offers, proto.ChatPluginOffer{Name: p.name, Language: cutUTF8(lang, 40), Description: cutUTF8(p.description, chatStrMax)})
				break
			}
		}
		if len(offers) >= offersMax {
			break
		}
	}
	c.setOffers(offers)
}

// setOffers keeps the offers and writes a jad_plugins line.
func (c *chat) setOffers(offers []proto.ChatPluginOffer) {
	c.mu.Lock()
	c.state.PluginOffers = offers
	c.mu.Unlock()
	if offers == nil {
		offers = []proto.ChatPluginOffer{}
	}
	c.emitLine(map[string]any{"type": "jad_plugins", "offers": offers})
}

// install installs a plugin and loads it into the chat.
func (c *chat) install(name string) error {
	c.emitLine(map[string]any{"type": "jad_plugin", "name": name, "status": "installing"})
	if err := c.cli(pluginTimeout, "plugin", "install", name+"@"+pluginCatalog); err != nil {
		c.emitLine(map[string]any{"type": "jad_plugin", "name": name, "status": "failed", "error": cutUTF8(err.Error(), chatErrMax)})
		return nil
	}
	c.mu.Lock()
	offers := slices.DeleteFunc(slices.Clone(c.state.PluginOffers), func(o proto.ChatPluginOffer) bool { return o.Name == name })
	c.mu.Unlock()
	c.setOffers(offers)
	c.emitLine(map[string]any{"type": "jad_plugin", "name": name, "status": "installed"})
	return c.reload()
}

// installedPlugins returns the names of the installed plugins.
func (c *chat) installedPlugins() (map[string]bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), mcpCLITimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.claude, "plugin", "list", "--json")
	cmd.Dir, cmd.Env = c.dir, c.env
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var list []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, p := range list {
		name, _, _ := strings.Cut(p.ID, "@")
		names[name] = true
	}
	return names, nil
}

// catalogPlugin is an LSP plugin of the catalog.
type catalogPlugin struct {
	name, description string
	servers           []catalogLSP
}

type catalogLSP struct {
	command string
	exts    map[string]string // file extension -> language
}

// readCatalog reads the LSP plugins of a marketplace file.
func readCatalog(path string) []catalogPlugin {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m struct {
		Plugins []struct {
			Name        string                     `json:"name"`
			Description string                     `json:"description"`
			LSP         map[string]json.RawMessage `json:"lspServers"`
		} `json:"plugins"`
	}
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	var out []catalogPlugin
	for _, p := range m.Plugins {
		if !mcpName.MatchString(p.Name) || len(p.LSP) == 0 {
			continue
		}
		cp := catalogPlugin{name: p.Name, description: p.Description}
		for _, raw := range p.LSP {
			var s struct {
				Command string            `json:"command"`
				Exts    map[string]string `json:"extensionToLanguage"`
			}
			if json.Unmarshal(raw, &s) == nil && s.Command != "" && len(s.Exts) > 0 {
				cp.servers = append(cp.servers, catalogLSP{command: s.Command, exts: s.Exts})
			}
		}
		if len(cp.servers) > 0 {
			out = append(out, cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// repoExtensions returns the file extensions in dir, as ".go". It reads at
// most scanEntriesMax entries and scanDepthMax levels.
func repoExtensions(dir string) map[string]bool {
	exts := map[string]bool{}
	n := 0
	root := filepath.Clean(dir)
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if n++; n > scanEntriesMax {
			return filepath.SkipAll
		}
		if d.IsDir() {
			if p != root && (scanSkip[d.Name()] || strings.Count(p[len(root):], string(filepath.Separator)) > scanDepthMax) {
				return filepath.SkipDir
			}
			return nil
		}
		if e := filepath.Ext(d.Name()); e != "" {
			exts[e] = true
		}
		return nil
	})
	return exts
}

// onPath reports whether command is an executable file in a directory of
// path.
func onPath(path, command string) bool {
	if command == "" || strings.ContainsRune(command, '/') {
		return false
	}
	for _, d := range filepath.SplitList(path) {
		if d == "" {
			continue
		}
		if fi, err := os.Stat(filepath.Join(d, command)); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}

// The approvals of servers of .mcp.json, per session directory, in the
// state directory of the guest.
var approvalsMu sync.Mutex

func approvalsPath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "jad-guest", approvalsFile)
}

func readApprovals() map[string]map[string]string {
	all := map[string]map[string]string{}
	if b, err := os.ReadFile(approvalsPath()); err == nil {
		_ = json.Unmarshal(b, &all) // a bad file counts as empty
	}
	return all
}

// loadApprovals returns the approvals of dir: server name -> hash.
func loadApprovals(dir string) map[string]string {
	approvalsMu.Lock()
	defer approvalsMu.Unlock()
	m := readApprovals()[dir]
	if m == nil {
		m = map[string]string{}
	}
	return m
}

// saveApprovals replaces the approvals of dir.
func saveApprovals(dir string, approved map[string]string) error {
	approvalsMu.Lock()
	defer approvalsMu.Unlock()
	all := readApprovals()
	if len(approved) == 0 {
		delete(all, dir)
	} else {
		if _, ok := all[dir]; !ok && len(all) >= approvalsDirMax {
			return errors.New("too many directories with approved MCP servers")
		}
		all[dir] = approved
	}
	b, err := json.Marshal(all)
	if err != nil {
		return err
	}
	p := approvalsPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return fsutil.WriteAtomic(p, b, 0o600)
}
