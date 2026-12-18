package guest

import (
	"fmt"
	"os"
	"path/filepath"
)

// skillLinks are the skill directories of the agents in the home directory,
// by their name below the skills directory of the container (ADR-009).
var skillLinks = []struct{ Name, Home string }{
	{"claude", ".claude/skills"},
	{"agents", ".agents/skills"},
}

// linkSkills links the skill directories of the agents to the read-only
// host skills. It runs as the agent, so it makes the parent directories
// with the owner that the agent needs. A directory or a link of the agent
// stays; a link of the guest whose mount is gone goes.
func linkSkills(skillsDir, home string) []error {
	if skillsDir == "" || home == "" {
		return nil
	}
	var errs []error
	for _, l := range skillLinks {
		src := filepath.Join(skillsDir, l.Name)
		dst := filepath.Join(home, l.Home)
		target, lerr := os.Readlink(dst)
		ours := lerr == nil && target == src
		if fi, err := os.Stat(src); err != nil || !fi.IsDir() {
			if ours {
				if err := os.Remove(dst); err != nil {
					errs = append(errs, err)
				}
			}
			continue
		}
		if ours {
			continue
		}
		if _, err := os.Lstat(dst); err == nil {
			errs = append(errs, fmt.Errorf("skills: %s exists, so the host skills are not linked there", dst))
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := os.Symlink(src, dst); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}
