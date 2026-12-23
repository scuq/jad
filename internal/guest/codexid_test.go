package guest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenRollout(t *testing.T) {
	proc := t.TempDir()
	const id = "019b4f2e-7c1a-7d33-9a2e-1f2b3c4d5e6f"
	mk := func(pid, stat, link string) {
		_ = os.MkdirAll(filepath.Join(proc, pid, "fd"), 0o755)
		_ = os.WriteFile(filepath.Join(proc, pid, "stat"), []byte(stat), 0o644)
		if link != "" {
			_ = os.Symlink(link, filepath.Join(proc, pid, "fd", "7"))
		}
	}
	// The node wrapper leads group 40, its child codex has the rollout open.
	mk("40", "40 (node) S 1 40 40 0", "")
	mk("41", "41 (codex (x)) S 40 40 40 0", "/home/jad/.codex/sessions/2026/12/23/rollout-2026-12-23T10-00-00-"+id+".jsonl")
	// A process of another group with another rollout.
	mk("50", "50 (codex) S 1 50 50 0", "/home/jad/.codex/sessions/2026/12/23/rollout-x-00000000-0000-0000-0000-000000000000.jsonl")
	if got := openRollout(proc, 40); got != id {
		t.Fatalf("openRollout = %q", got)
	}
	if got := openRollout(proc, 60); got != "" {
		t.Fatalf("a group without codex: %q", got)
	}
}
