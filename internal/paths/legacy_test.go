package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateLegacy(t *testing.T) {
	base := t.TempDir()
	p := Paths{
		State:  filepath.Join(base, "state", "jad"),
		Config: filepath.Join(base, "config", "jad"),
	}
	oldState := filepath.Join(base, "state", LegacyName)
	oldConfig := filepath.Join(base, "config", LegacyName)
	for _, d := range []string{oldState, oldConfig} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(oldState, "repos.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A jad config directory exists already: the old one stays.
	if err := os.MkdirAll(p.Config, 0o700); err != nil {
		t.Fatal(err)
	}

	moved, err := MigrateLegacy(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(moved) != 1 || moved[0] != oldState {
		t.Fatalf("moved %v, want only %s", moved, oldState)
	}
	if _, err := os.Stat(filepath.Join(p.State, "repos.json")); err != nil {
		t.Errorf("state did not move: %v", err)
	}
	if _, err := os.Stat(oldConfig); err != nil {
		t.Errorf("the old config must stay when the new one exists: %v", err)
	}

	moved, err = MigrateLegacy(p)
	if err != nil || len(moved) != 0 {
		t.Fatalf("second run: moved %v, err %v", moved, err)
	}
}

func TestMigrateLegacyNothingToDo(t *testing.T) {
	base := t.TempDir()
	p := Paths{State: filepath.Join(base, "s", "jad"), Config: filepath.Join(base, "c", "jad")}
	moved, err := MigrateLegacy(p)
	if err != nil || len(moved) != 0 {
		t.Fatalf("moved %v, err %v", moved, err)
	}
}
