package guest

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWriteJadSkill(t *testing.T) {
	home := t.TempDir()
	plugin, err := writeJadSkill(home)
	if err != nil || plugin != filepath.Join(home, claudePlugin) {
		t.Fatalf("plugin %q, %v", plugin, err)
	}
	for _, p := range []string{
		filepath.Join(home, codexSkill, "SKILL.md"),
		filepath.Join(plugin, "skills", "jad", "SKILL.md"),
	} {
		if b, err := os.ReadFile(p); err != nil || !bytes.Equal(b, jadSkill) {
			t.Errorf("%s: %v", p, err)
		}
	}
	if !bytes.HasPrefix(jadSkill, []byte("---\nname: jad\ndescription: ")) {
		t.Error("the skill has no frontmatter with name and description")
	}

	// An edited copy and a symlink in place of a copy come back at the next start.
	codex := filepath.Join(home, codexSkill, "SKILL.md")
	if err := os.WriteFile(codex, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(plugin, "skills", "jad", "SKILL.md")
	other := filepath.Join(home, "other")
	if err := os.WriteFile(other, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(claude); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, claude); err != nil {
		t.Fatal(err)
	}
	if _, err := writeJadSkill(home); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{codex, claude} {
		if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
			t.Errorf("%s is not a file again: %v", p, err)
		}
		if b, _ := os.ReadFile(p); !bytes.Equal(b, jadSkill) {
			t.Errorf("%s has other content", p)
		}
	}
	if b, _ := os.ReadFile(other); string(b) != "keep" {
		t.Error("the target of the symlink changed")
	}

	// Without a usable home, there is no plugin. A file in place of the
	// home directory fails also for root, as in CI.
	bad := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(bad, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if plugin, err := writeJadSkill(bad); plugin != "" || err == nil {
		t.Errorf("unusable home: plugin %q, %v", plugin, err)
	}
}

func TestPluginArgv(t *testing.T) {
	for _, c := range []struct {
		argv         []string
		kind, plugin string
		want         string
	}{
		{[]string{"claude", "--resume", "x"}, "claude", "/p", "claude --plugin-dir /p --resume x"},
		{[]string{"/usr/local/bin/claude", "-p"}, KindChat, "/p", "/usr/local/bin/claude --plugin-dir /p -p"},
		{[]string{"codex"}, "codex", "/p", "codex"},
		{[]string{"bash"}, "shell", "/p", "bash"},
		{[]string{"claude"}, "claude", "", "claude"},
	} {
		in := slices.Clone(c.argv)
		got := strings.Join(pluginArgv(c.argv, c.kind, c.plugin), " ")
		if got != c.want {
			t.Errorf("%v %s: %q, want %q", c.argv, c.kind, got, c.want)
		}
		if !slices.Equal(in, c.argv) {
			t.Errorf("argv changed: %v", c.argv)
		}
	}
}
