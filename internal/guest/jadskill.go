package guest

import (
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// jadSkill tells the agents how the container works (ADR-025).
//
//go:embed jadskill/SKILL.md
var jadSkill []byte

// claudePlugin is the directory of the Claude Code plugin with the jad
// skill, below the home directory. Codex finds its skill in codexSkill.
const (
	claudePlugin = ".local/share/jad/claude-plugin"
	codexSkill   = ".codex/skills/jad"
)

const pluginJSON = `{"name": "jad", "description": "How the jad container works, and what it permits.", "version": "1.0.0"}` + "\n"

// writeJadSkill writes the jad skill for Codex and the Claude Code plugin
// into home, again at each start, so a changed or deleted copy comes back.
// It returns the plugin directory, or "" if the plugin is not complete.
func writeJadSkill(home string) (string, error) {
	plugin := filepath.Join(home, claudePlugin)
	files := []struct {
		path string
		data []byte
	}{
		{filepath.Join(home, codexSkill, "SKILL.md"), jadSkill},
		{filepath.Join(plugin, ".claude-plugin", "plugin.json"), []byte(pluginJSON)},
		{filepath.Join(plugin, "skills", "jad", "SKILL.md"), jadSkill},
	}
	var errs []error
	for _, f := range files {
		errs = append(errs, writeOwn(f.path, f.data))
	}
	if errs[1] != nil || errs[2] != nil {
		plugin = ""
	}
	return plugin, errors.Join(errs...)
}

// writeOwn replaces path with data through a temporary file, so a reader
// never sees half a file. A symlink at path goes, and is not followed.
func writeOwn(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	_ = os.Remove(tmp)
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// pluginArgv adds the jad plugin to the command line of a claude or chat
// session. Other sessions, and a guest without the plugin, keep argv.
func pluginArgv(argv []string, kind, plugin string) []string {
	if plugin == "" || (kind != "claude" && kind != KindChat) || filepath.Base(argv[0]) != "claude" {
		return argv
	}
	return slices.Concat(argv[:1], []string{"--plugin-dir", plugin}, argv[1:])
}
