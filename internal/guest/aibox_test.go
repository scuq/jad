package guest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, work, dir, name, front string) string {
	t.Helper()
	p := filepath.Join(work, dir, name, "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(front), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func claudeOverrides(t *testing.T, home string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	o, _ := s["skillOverrides"].(map[string]any)
	return o
}

func TestTurnOffAibox(t *testing.T) {
	work, home := t.TempDir(), t.TempDir()
	writeSkill(t, work, ".claude/skills", "box", "---\nname: aibox-container\ndescription: The box.\n---\n")
	writeSkill(t, work, ".claude/skills", "own", "---\nname: own\ndescription: \"Runs in AIBox.\"\n---\n")
	writeSkill(t, work, ".claude/skills", "other", "---\nname: other\ndescription: Formats Go.\n---\n")
	codexPath := writeSkill(t, work, ".agents/skills", "aibox-net", "no front matter\n")
	before := map[string]string{}
	filepath.Walk(work, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			b, _ := os.ReadFile(p)
			before[p] = string(b)
		}
		return nil
	})

	// The user has settings, and an own override for "own".
	settings := `{"model": "opus", "skillOverrides": {"own": "on"}}`
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	userToml := "model = \"gpt-5\"\n\n[profiles.fast]\nmodel = \"mini\"\n"
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte(userToml), 0o600); err != nil {
		t.Fatal(err)
	}

	found, err := turnOffAibox(work, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 3 {
		t.Fatalf("found %+v, want box, own, and aibox-net", found)
	}
	o := claudeOverrides(t, home)
	if o["aibox-container"] != "off" || o["own"] != "on" || o["other"] != nil {
		t.Errorf("overrides %v", o)
	}
	toml, _ := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	want := userToml + "\n" + codexBegin + "\n[[skills.config]]\npath = \"" + codexPath + "\"\nenabled = false\n\n" + codexEnd + "\n"
	if string(toml) != want {
		t.Errorf("config.toml:\n%s\nwant:\n%s", toml, want)
	}

	// A second start changes nothing.
	if _, err := turnOffAibox(work, home); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(filepath.Join(home, ".codex", "config.toml")); string(again) != want {
		t.Errorf("second start:\n%s", again)
	}

	// The repo stays as it was.
	for p, b := range before {
		if now, _ := os.ReadFile(p); string(now) != b {
			t.Errorf("%s changed", p)
		}
	}

	// When the skills leave the repo, the guest removes its own entries only.
	if err := os.RemoveAll(filepath.Join(work, ".claude")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(work, ".agents")); err != nil {
		t.Fatal(err)
	}
	if _, err := turnOffAibox(work, home); err != nil {
		t.Fatal(err)
	}
	o = claudeOverrides(t, home)
	if o["aibox-container"] != nil || o["own"] != "on" {
		t.Errorf("overrides after removal %v", o)
	}
	if toml, _ := os.ReadFile(filepath.Join(home, ".codex", "config.toml")); string(toml) != userToml {
		t.Errorf("config.toml after removal:\n%q", toml)
	}
}

func TestTurnOffAiboxBadSettings(t *testing.T) {
	work, home := t.TempDir(), t.TempDir()
	writeSkill(t, work, ".claude/skills", "aibox", "---\nname: aibox\n---\n")
	p := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := turnOffAibox(work, home); err == nil || !strings.Contains(err.Error(), "stay on") {
		t.Errorf("error %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "{not json" {
		t.Error("the guest changed settings that it cannot read")
	}
}

func TestTurnOffAiboxNothing(t *testing.T) {
	work, home := t.TempDir(), t.TempDir()
	if found, err := turnOffAibox(work, home); err != nil || len(found) != 0 {
		t.Fatalf("%v %v", found, err)
	}
	for _, p := range []string{".claude/settings.json", ".codex/config.toml", aiboxState} {
		if _, err := os.Stat(filepath.Join(home, p)); err == nil {
			t.Errorf("%s written for a repo without aibox skills", p)
		}
	}
}
