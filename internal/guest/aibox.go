package guest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// aiboxSkill is a skill that aibox put into a repo. jad replaces aibox, so
// the guest turns such a skill off for the agents (F091).
type aiboxSkill struct {
	Agent string // "claude" for .claude/skills, "codex" for .agents/skills
	Name  string // the name of the skill: its name line, else its directory
	Path  string // the SKILL.md file
}

// aiboxDirs are the skill directories of a repo, by agent.
var aiboxDirs = []struct{ Agent, Dir string }{
	{"claude", ".claude/skills"},
	{"codex", ".agents/skills"},
}

// aiboxState is the file of the guest with the Claude skills that it
// turned off, so it can turn them on again when they leave the repo.
const aiboxState = ".local/share/jad/aibox-off.json"

// The block of the guest in the Codex config. The guest writes it again at
// each start and changes nothing outside it.
const (
	codexBegin = "# jad: aibox skills off (begin), written by jad-guest at each start"
	codexEnd   = "# jad: aibox skills off (end)"
)

// findAibox returns the skills of the repo in work whose directory name,
// name, or description names aibox, in a fixed order.
func findAibox(work string) []aiboxSkill {
	var out []aiboxSkill
	for _, d := range aiboxDirs {
		entries, err := os.ReadDir(filepath.Join(work, d.Dir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			path := filepath.Join(work, d.Dir, e.Name(), "SKILL.md")
			name, desc, err := skillFront(path)
			if err != nil {
				continue
			}
			if name == "" {
				name = e.Name()
			}
			if aiboxWord(e.Name()) || aiboxWord(name) || aiboxWord(desc) {
				out = append(out, aiboxSkill{Agent: d.Agent, Name: name, Path: path})
			}
		}
	}
	return out
}

func aiboxWord(s string) bool { return strings.Contains(strings.ToLower(s), "aibox") }

// skillFront reads the name and the description of the front matter of a
// SKILL.md file. It reads 64 KiB at most: the front matter is at the start.
func skillFront(path string) (name, desc string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(io.LimitReader(f, 64<<10))
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "---" {
		return "", "", nil
	}
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "---" {
			break
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch strings.TrimSpace(k) {
		case "name":
			name = v
		case "description":
			desc = v
		}
	}
	return name, desc, nil
}

// turnOffAibox turns the aibox skills of the repo in work off in the
// settings of the agents in home, and turns on again the skills that it
// turned off before and that are gone. It never writes into work.
func turnOffAibox(work, home string) ([]aiboxSkill, error) {
	found := findAibox(work)
	var claude, codex []string
	for _, s := range found {
		if s.Agent == "claude" {
			claude = append(claude, s.Name)
		} else {
			codex = append(codex, s.Path)
		}
	}
	return found, errors.Join(claudeOff(home, claude), codexOff(home, codex))
}

// claudeOff sets each name to "off" in skillOverrides of the Claude Code
// settings. An entry that the user set stays as it is.
func claudeOff(home string, names []string) error {
	statePath := filepath.Join(home, aiboxState)
	var ours []string
	if b, err := os.ReadFile(statePath); err == nil {
		_ = json.Unmarshal(b, &ours)
	}
	if len(names) == 0 && len(ours) == 0 {
		return nil
	}
	path := filepath.Join(home, ".claude", "settings.json")
	settings := map[string]any{}
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &settings); err != nil {
			return fmt.Errorf("%s: %w, so the aibox skills stay on for Claude Code", path, err)
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	over, _ := settings["skillOverrides"].(map[string]any)
	if over == nil {
		over = map[string]any{}
	}
	var keep []string
	for _, n := range ours {
		if !slices.Contains(names, n) && over[n] == "off" {
			delete(over, n)
		}
	}
	for _, n := range names {
		v, set := over[n]
		if !set || (v == "off" && slices.Contains(ours, n)) {
			over[n] = "off"
			keep = append(keep, n)
		}
	}
	if len(over) == 0 {
		delete(settings, "skillOverrides")
	} else {
		settings["skillOverrides"] = over
	}
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	if !bytes.Equal(out, b) {
		if err := writeOwn(path, out); err != nil {
			return err
		}
	}
	state, _ := json.Marshal(keep)
	return writeOwn(statePath, state)
}

// codexOff writes the block of the guest in the Codex config, with one
// skills.config entry with enabled = false for each path.
func codexOff(home string, paths []string) error {
	path := filepath.Join(home, ".codex", "config.toml")
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	rest := stripBlock(string(b))
	var blk strings.Builder
	if len(paths) > 0 {
		if rest != "" && !strings.HasSuffix(rest, "\n\n") {
			blk.WriteString("\n")
		}
		blk.WriteString(codexBegin + "\n")
		for _, p := range paths {
			fmt.Fprintf(&blk, "[[skills.config]]\npath = %s\nenabled = false\n\n", strconv.Quote(p))
		}
		blk.WriteString(codexEnd + "\n")
	}
	out := rest + blk.String()
	if out == string(b) {
		return nil
	}
	return writeOwn(path, []byte(out))
}

// stripBlock removes the block of the guest from a Codex config.
func stripBlock(s string) string {
	i := strings.Index(s, codexBegin)
	if i < 0 {
		return s
	}
	j := strings.Index(s[i:], codexEnd)
	if j < 0 {
		return s
	}
	end := i + j + len(codexEnd)
	if end < len(s) && s[end] == '\n' {
		end++
	}
	return strings.TrimRight(s[:i], "\n") + trimNL(s[:i]) + s[end:]
}

// trimNL keeps one line end after the text before the block, if any.
func trimNL(before string) string {
	if strings.TrimRight(before, "\n") == "" {
		return ""
	}
	return "\n"
}
