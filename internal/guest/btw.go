package guest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/scuq/jad/internal/proto"
)

// A side question (/btw) asks claude about the chat while the chat goes
// on. claude -p in stream-json mode has no /btw, so the guest runs a
// second claude on a fork of the conversation: no tools, no MCP servers,
// no hooks, and nothing saved. The answer comes as a jad_btw line and does
// not go into the conversation.
const (
	btwMax     = 4               // side questions that run at the same time
	btwTimeout = 5 * time.Minute // one side question
	btwTextMax = 16 << 10        // one side question, in bytes
	btwOutMax  = 4 << 20         // the output of claude
	btwAnsMax  = 256 << 10       // the answer that the browser gets
	btwPrompt  = "The user asks a side question while the main task goes on. " +
		"Answer it briefly from what you know of the conversation. " +
		"You have no tools, and this answer does not go into the conversation."
)

// ErrBtw reports a side question that cannot start.
var ErrBtw = errors.New("side question")

// btwArgs returns the arguments of claude for a side question on the
// conversation id, with the model value of the chat or "".
func btwArgs(id, model string) []string {
	args := []string{
		"-p", "--resume", id, "--fork-session", "--no-session-persistence",
		"--tools", "", "--strict-mcp-config", "--settings", `{"disableAllHooks":true}`,
		"--append-system-prompt", btwPrompt, "--output-format", "json",
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	return args
}

// btw starts a side question. A jad_btw line with the state running comes
// at once, and a second one with the answer or the error when claude ends.
func (c *chat) btw(cmd proto.ChatCmd) error {
	q := strings.TrimSpace(cmd.Text)
	if q == "" || len(q) > btwTextMax {
		return fmt.Errorf("%w: text of 1 to %d bytes", ErrChatCmd, btwTextMax)
	}
	c.mu.Lock()
	id, model, claude := c.state.ClaudeID, c.state.Model, c.claude
	switch {
	case claude == "":
		c.mu.Unlock()
		return fmt.Errorf("%w: this chat cannot start claude", ErrBtw)
	case id == "":
		c.mu.Unlock()
		return fmt.Errorf("%w: the conversation has no id yet: send a message first", ErrBtw)
	case c.btwRun >= btwMax:
		c.mu.Unlock()
		return fmt.Errorf("%w: %d side questions run already", ErrBtw, btwMax)
	}
	c.btwRun++
	c.btwNext++
	n := c.btwNext
	ctx := c.btwCtx
	c.mu.Unlock()

	c.emitLine(map[string]any{"type": "jad_btw", "id": n, "question": q, "state": "running"})
	go func() {
		line := map[string]any{"type": "jad_btw", "id": n, "question": q}
		ans, cost, err := c.runBtw(ctx, id, model, q)
		if err != nil {
			line["state"], line["error"] = "failed", cutUTF8(err.Error(), chatErrMax)
		} else {
			line["state"], line["answer"], line["cost_usd"] = "done", cutUTF8(ans, btwAnsMax), cost
		}
		c.mu.Lock()
		c.btwRun--
		c.mu.Unlock()
		c.emitLine(line)
	}()
	return nil
}

// runBtw runs claude for one side question and returns the answer and the
// cost in USD. The question goes on stdin, not into the argv.
func (c *chat) runBtw(parent context.Context, id, model, q string) (string, float64, error) {
	ctx, cancel := context.WithTimeout(parent, btwTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.claude, btwArgs(id, model)...)
	cmd.Dir, cmd.Env = c.dir, c.env
	cmd.Stdin = strings.NewReader(q)
	var out capped
	out.max = btwOutMax
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return parseBtw(out.b.Bytes(), err, ctx.Err())
}

// parseBtw reads the result of claude --output-format json.
func parseBtw(out []byte, runErr, ctxErr error) (string, float64, error) {
	switch {
	case errors.Is(ctxErr, context.DeadlineExceeded):
		return "", 0, fmt.Errorf("no answer within %s", btwTimeout)
	case errors.Is(ctxErr, context.Canceled):
		return "", 0, errors.New("the chat ended")
	}
	var r struct {
		Type    string  `json:"type"`
		IsError bool    `json:"is_error"`
		Result  string  `json:"result"`
		Cost    float64 `json:"total_cost_usd"`
	}
	// The result is the last line: a warning on stderr can come first.
	lines := bytes.Split(bytes.TrimSpace(out), []byte("\n"))
	if json.Unmarshal(lines[len(lines)-1], &r) != nil || r.Type != "result" {
		msg := strings.TrimSpace(string(bytes.ToValidUTF8(out, nil)))
		if msg == "" && runErr != nil {
			msg = runErr.Error()
		}
		if msg == "" {
			msg = "claude gave no result"
		}
		return "", 0, errors.New(cutUTF8(msg, chatErrMax))
	}
	if r.IsError {
		if r.Result == "" {
			r.Result = "claude reported an error"
		}
		return "", r.Cost, errors.New(cutUTF8(r.Result, chatErrMax))
	}
	return r.Result, r.Cost, nil
}

// capped keeps the first max bytes that it gets and drops the rest.
type capped struct {
	b   bytes.Buffer
	max int
}

func (w *capped) Write(p []byte) (int, error) {
	if room := w.max - w.b.Len(); room > 0 {
		w.b.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// stopBtw ends the side questions of a chat that ended.
func (c *chat) stopBtw() {
	c.btwStop()
}
