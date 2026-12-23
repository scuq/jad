package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/scuq/jad/internal/fsutil"
)

// reopenEntry is an agent session that runs at the stop of a container, and
// that the next start of the container resumes.
type reopenEntry struct {
	Kind   string `json:"kind"`   // chat, claude, or codex
	Resume string `json:"resume"` // the session id of Claude or Codex
}

// reopenWait is the time that a start waits for the guest before it resumes
// the sessions. The guest connects within a second after the container
// starts; a slow host or a pull of the image can take longer.
const reopenWait = time.Minute

func (d *Daemon) reopenPath(id string) string {
	return filepath.Join(d.opt.Paths.RepoState(id), "reopen.json")
}

// saveReopen writes the agent sessions of the repo that run and have the
// id of their conversation. A start of the container resumes them. A
// crash of the container leaves the list of the last change.
func (d *Daemon) saveReopen(ctx context.Context, id string) {
	list, err := d.Sessions(ctx, id)
	if err != nil {
		return
	}
	out := []reopenEntry{}
	for _, s := range list {
		if s.Running && sessionResumes(s.Kind) && chatID.MatchString(s.Resume) {
			out = append(out, reopenEntry{Kind: s.Kind, Resume: s.Resume})
		}
	}
	d.reopenMu.Lock()
	defer d.reopenMu.Unlock()
	if len(out) == 0 {
		_ = os.Remove(d.reopenPath(id))
		return
	}
	b, _ := json.Marshal(out)
	if err := os.MkdirAll(d.opt.Paths.RepoState(id), 0o700); err != nil {
		return
	}
	if err := fsutil.WriteAtomic(d.reopenPath(id), b, 0o600); err != nil {
		d.log.Warn("save the open sessions", "repo", id, "err", err)
	}
}

// sessionsChanged saves the open sessions after a change in the guest,
// unless the container stops: its sessions end then, and the list of the
// stop must stay.
func (d *Daemon) sessionsChanged(id string) {
	d.mu.Lock()
	in := d.inst[id]
	d.mu.Unlock()
	if in == nil || in.stopping.Load() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		d.saveReopen(ctx, id)
	}()
}

// takeReopen returns the saved sessions of the repo and removes the file,
// so a second start does not open them again.
func (d *Daemon) takeReopen(id string) []reopenEntry {
	d.reopenMu.Lock()
	defer d.reopenMu.Unlock()
	b, err := os.ReadFile(d.reopenPath(id))
	if err != nil {
		return nil
	}
	_ = os.Remove(d.reopenPath(id))
	var list []reopenEntry
	if json.Unmarshal(b, &list) != nil {
		return nil
	}
	out := list[:0]
	for _, e := range list {
		if sessionResumes(e.Kind) && chatID.MatchString(e.Resume) && len(out) < 16 {
			out = append(out, e)
		}
	}
	return out
}

// reopen waits for the guest of a new container and resumes the sessions
// that ran at the last stop.
func (d *Daemon) reopen(id string) {
	list := d.takeReopen(id)
	if len(list) == 0 {
		return
	}
	deadline := time.Now().Add(reopenWait)
	for {
		if _, err := d.guest(id); err == nil {
			break
		}
		if time.Now().After(deadline) {
			d.log.Warn("resume the open sessions: the guest did not connect", "repo", id)
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	for _, e := range list {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_, err := d.StartSession(ctx, id, e.Kind, 120, 40, e.Resume)
		cancel()
		if err != nil && !errors.Is(err, context.Canceled) {
			d.log.Warn("resume a session", "repo", id, "kind", e.Kind, "err", err)
		}
	}
}

// sessionResumes reports whether a session of the kind continues its
// conversation after a restart.
func sessionResumes(kind string) bool {
	return kind == "chat" || kind == "claude" || kind == "codex"
}
