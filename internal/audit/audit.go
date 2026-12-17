// Package audit appends one JSON line for each security-relevant action to
// the audit log. The log never holds a secret value.
package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Entry is one line of the audit log.
type Entry struct {
	Time   time.Time      `json:"time"`
	Actor  string         `json:"actor"` // user, daemon, or guest
	Action string         `json:"action"`
	Repo   string         `json:"repo,omitempty"`
	Detail map[string]any `json:"detail,omitempty"`
	Error  string         `json:"error,omitempty"`
}

// Log is an open audit log.
type Log struct {
	mu sync.Mutex
	f  *os.File
}

// Open opens the log at path for append, with mode 0600.
func Open(path string) (*Log, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	return &Log{f: f}, nil
}

// Record appends one entry. If err is not nil, the entry records the
// action as failed.
func (l *Log) Record(actor, action, repo string, detail map[string]any, err error) error {
	e := Entry{Time: time.Now().UTC(), Actor: actor, Action: action, Repo: repo, Detail: detail}
	if err != nil {
		e.Error = err.Error()
	}
	b, merr := json.Marshal(e)
	if merr != nil {
		return merr
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, werr := l.f.Write(append(b, '\n'))
	return werr
}

// Close closes the log.
func (l *Log) Close() error { return l.f.Close() }
