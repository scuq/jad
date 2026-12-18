package guest

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/scuq/aditor/internal/proto"
)

const (
	// maxFiles bounds the list for quick open. It must fit into one frame.
	maxFiles = 20000
	// maxMatches bounds one search, as the editor shows it.
	maxMatches = 1000
	// maxText bounds the text of one match line.
	maxText = 300
	// searchTimeout stops a search of a large tree.
	searchTimeout = 10 * time.Second
)

// rg runs ripgrep in the work directory with no shell, and calls line for
// each line of its output until line returns false. The work directory is
// the only path: ripgrep prints paths relative to it.
func (s *Server) rg(args []string, line func([]byte) bool) error {
	if s.root == nil {
		return errNoWork
	}
	ctx, cancel := context.WithTimeout(context.Background(), searchTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "rg", args...)
	cmd.Dir = s.cfg.WorkDir
	// No config file of the user: it could add options such as --follow.
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "RIPGREP_CONFIG_PATH="}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := startOwn(cmd); err != nil {
		return err
	}
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	stopped := false
	for sc.Scan() {
		if !line(sc.Bytes()) {
			stopped = true
			break
		}
	}
	if stopped {
		cancel()
	}
	err = waitOwn(cmd)
	var ee *exec.ExitError
	switch {
	case stopped, ctx.Err() == context.DeadlineExceeded:
		return nil
	case errors.As(err, &ee) && ee.ExitCode() == 1:
		return nil // no match
	}
	return err
}

// fsFiles lists the files of the work directory without the ignored ones.
func (s *Server) fsFiles() (proto.FsFiles, error) {
	out := proto.FsFiles{Paths: []string{}}
	err := s.rg([]string{"--files", "--hidden", "--glob", "!.git", "--sort", "path"}, func(b []byte) bool {
		if len(out.Paths) == maxFiles {
			out.Truncated = true
			return false
		}
		out.Paths = append(out.Paths, string(b))
		return true
	})
	return out, err
}

// rgMatch is the part of a match line of rg --json that the search uses.
type rgMatch struct {
	Type string `json:"type"`
	Data struct {
		Path       struct{ Text string } `json:"path"`
		Lines      struct{ Text string } `json:"lines"`
		LineNumber int                   `json:"line_number"`
		Submatches []struct {
			Start int `json:"start"`
		} `json:"submatches"`
	} `json:"data"`
}

// fsSearch searches the text of the files. The query is a literal unless
// Regex is true, and the search ignores case unless Case is true.
func (s *Server) fsSearch(q proto.FsSearch) (proto.FsMatches, error) {
	out := proto.FsMatches{Matches: []proto.FsMatch{}}
	if strings.TrimSpace(q.Query) == "" {
		return out, nil
	}
	args := []string{"--json", "--hidden", "--glob", "!.git", "--max-columns", "1000", "--max-filesize", "2M"}
	if !q.Regex {
		args = append(args, "--fixed-strings")
	}
	if !q.Case {
		args = append(args, "--ignore-case")
	}
	args = append(args, "-e", q.Query)
	err := s.rg(args, func(b []byte) bool {
		var m rgMatch
		if json.Unmarshal(b, &m) != nil || m.Type != "match" {
			return true
		}
		if len(out.Matches) == maxMatches {
			out.Truncated = true
			return false
		}
		text := strings.TrimRight(m.Data.Lines.Text, "\r\n")
		col := 1
		if len(m.Data.Submatches) > 0 {
			// ripgrep counts bytes; the editor counts UTF-16 units.
			col = len([]rune(text[:min(m.Data.Submatches[0].Start, len(text))])) + 1
		}
		if r := []rune(text); len(r) > maxText {
			text = string(r[:maxText])
		}
		out.Matches = append(out.Matches, proto.FsMatch{Path: m.Data.Path.Text, Line: m.Data.LineNumber, Col: col, Text: text})
		return true
	})
	return out, err
}
