package guest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"unicode/utf8"

	"github.com/scuq/aditor/internal/proto"
)

// git runs git in the work directory and returns its output, at most limit
// bytes. core.fsmonitor=false keeps a repo config from starting a program,
// and GIT_OPTIONAL_LOCKS=0 keeps status from taking index.lock while an
// agent runs git.
func (s *Server) git(limit int64, args ...string) ([]byte, int, error) {
	if s.root == nil {
		return nil, 0, errNoWork
	}
	ctx, cancel := context.WithTimeout(context.Background(), searchTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.fsmonitor=false", "-c", "core.quotepath=false"}, args...)...)
	cmd.Dir = s.cfg.WorkDir
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/nonexistent", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, 0, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := startOwn(cmd); err != nil {
		return nil, 0, err
	}
	data, rerr := io.ReadAll(io.LimitReader(out, limit+1))
	_, _ = io.Copy(io.Discard, out)
	err = waitOwn(cmd)
	if rerr != nil {
		return nil, 0, rerr
	}
	if int64(len(data)) > limit {
		return nil, 0, fmt.Errorf("the output of git is larger than %d bytes", limit)
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return data, ee.ExitCode(), nil
	}
	return data, 0, err
}

// gitStatus reads git status --porcelain=v2. Its records end with NUL.
func (s *Server) gitStatus() (proto.GitStatus, error) {
	out := proto.GitStatus{Files: []proto.GitFile{}}
	data, code, err := s.git(4<<20, "status", "--porcelain=v2", "-z", "--branch", "--untracked-files=all")
	if err != nil {
		return out, err
	}
	if code != 0 {
		return out, nil // no git repository
	}
	out.Repo = true
	recs := strings.Split(string(data), "\x00")
	for i := 0; i < len(recs); i++ {
		rec := recs[i]
		switch {
		case strings.HasPrefix(rec, "# branch.head "):
			out.Branch = strings.TrimPrefix(rec, "# branch.head ")
		case strings.HasPrefix(rec, "1 "):
			if f := strings.SplitN(rec, " ", 9); len(f) == 9 {
				out.Files = append(out.Files, changed(f[1], f[8], ""))
			}
		case strings.HasPrefix(rec, "2 "):
			// The old path is the next record.
			if f := strings.SplitN(rec, " ", 10); len(f) == 10 && i+1 < len(recs) {
				gf := changed(f[1], f[9], recs[i+1])
				gf.Code = "R"
				out.Files = append(out.Files, gf)
				i++
			}
		case strings.HasPrefix(rec, "u "):
			if f := strings.SplitN(rec, " ", 11); len(f) == 11 {
				out.Files = append(out.Files, proto.GitFile{Path: f[10], Code: "U"})
			}
		case strings.HasPrefix(rec, "? "):
			out.Files = append(out.Files, proto.GitFile{Path: rec[2:], Code: "?"})
		}
	}
	return out, nil
}

// changed makes a GitFile from the XY field: X is the index, Y the work tree.
func changed(xy, path, orig string) proto.GitFile {
	x, y := xy[:1], xy[1:2]
	code := y
	if y == "." {
		code = x
	}
	return proto.GitFile{Path: path, Code: code, Staged: x != ".", Orig: orig}
}

// gitHead returns the text of a file in HEAD.
func (s *Server) gitHead(p string) (proto.GitHead, error) {
	rel, err := relPath(p)
	if err != nil {
		return proto.GitHead{}, err
	}
	data, code, err := s.git(proto.MaxFile, "show", "HEAD:"+rel)
	if err != nil {
		return proto.GitHead{}, err
	}
	if code != 0 {
		return proto.GitHead{Path: rel, New: true}, nil
	}
	if !utf8.Valid(data) {
		return proto.GitHead{}, fmt.Errorf("%s in HEAD is not UTF-8 text", rel)
	}
	return proto.GitHead{Path: rel, Content: string(data)}, nil
}
