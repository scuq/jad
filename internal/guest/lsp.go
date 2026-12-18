package guest

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/scuq/aditor/internal/proto"
)

// lspCommands are the language servers that the guest knows, each with its
// arguments for JSON-RPC on stdio.
var lspCommands = map[string][]string{
	"go":         {"gopls"},
	"typescript": {"typescript-language-server", "--stdio"},
	"python":     {"pyright-langserver", "--stdio"},
	"rust":       {"rust-analyzer"},
	"c":          {"clangd"},
}

// maxLspServers caps the servers of a guest. A page starts one server for
// each language, so the cap stops only a broken client.
const maxLspServers = 16

type lspServer struct {
	cmd *exec.Cmd
	wmu sync.Mutex
	in  io.WriteCloser
}

// lspStart starts the server of a language in the work directory, with no
// shell. Its messages go to the daemon as events until it exits.
func (s *Server) lspStart(lang string) (proto.LspStarted, error) {
	argv, ok := lspCommands[lang]
	if !ok {
		return proto.LspStarted{}, fmt.Errorf("no language server for %q", lang)
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return proto.LspStarted{}, fmt.Errorf("no language server for %s: %s is not installed in the image", lang, argv[0])
	}
	s.lmu.Lock()
	n := len(s.lsps)
	s.lmu.Unlock()
	if n >= maxLspServers {
		return proto.LspStarted{}, fmt.Errorf("%d language servers run already", n)
	}
	cmd := exec.Command(path, argv[1:]...)
	cmd.Dir = s.cfg.WorkDir
	cmd.Env = os.Environ()
	cmd.Stderr = io.Discard
	in, err := cmd.StdinPipe()
	if err != nil {
		return proto.LspStarted{}, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return proto.LspStarted{}, err
	}
	if err := startOwn(cmd); err != nil {
		return proto.LspStarted{}, err
	}
	ls := &lspServer{cmd: cmd, in: in}
	s.lmu.Lock()
	s.lspNext++
	id := s.lspNext
	s.lsps[id] = ls
	s.lmu.Unlock()
	go func() {
		readLsp(out, func(msg []byte) { s.sendEvent(proto.TopicLspMsg, proto.LspMsg{ID: id, Data: msg}) })
		code := 0
		if err := waitOwn(cmd); err != nil {
			code = -1
			if ee, ok := errors.AsType[*exec.ExitError](err); ok {
				code = ee.ExitCode()
			}
		}
		s.lmu.Lock()
		delete(s.lsps, id)
		s.lmu.Unlock()
		s.sendEvent(proto.TopicLspExit, proto.LspExit{ID: id, Code: code})
	}()
	return proto.LspStarted{ID: id, Command: strings.Join(argv, " ")}, nil
}

// readLsp reads the messages of a server: headers, an empty line, and a
// body of Content-Length bytes. It skips a message that is not JSON or is
// larger than proto.MaxLspMsg, and ends at the end of out or at a broken
// header.
func readLsp(out io.Reader, emit func([]byte)) {
	r := bufio.NewReaderSize(out, 64<<10)
	for {
		length := -1
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				break
			}
			if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "Content-Length") {
				length, err = strconv.Atoi(strings.TrimSpace(v))
				if err != nil {
					return
				}
			}
		}
		if length < 0 || length > 64<<20 {
			return
		}
		if length > proto.MaxLspMsg {
			if _, err := io.CopyN(io.Discard, r, int64(length)); err != nil {
				return
			}
			continue
		}
		body := make([]byte, length)
		if _, err := io.ReadFull(r, body); err != nil {
			return
		}
		if json.Valid(body) {
			emit(body)
		}
	}
}

// lspSend writes one message to a server, with its header.
func (s *Server) lspSend(m proto.LspMsg) error {
	s.lmu.Lock()
	ls := s.lsps[m.ID]
	s.lmu.Unlock()
	if ls == nil {
		return fmt.Errorf("no language server %d", m.ID)
	}
	if !json.Valid(m.Data) || len(m.Data) > proto.MaxLspMsg {
		return errors.New("the message is not JSON or too large")
	}
	ls.wmu.Lock()
	defer ls.wmu.Unlock()
	if _, err := fmt.Fprintf(ls.in, "Content-Length: %d\r\n\r\n", len(m.Data)); err != nil {
		return err
	}
	_, err := ls.in.Write(m.Data)
	return err
}

// lspStop ends a server. Its exit event follows.
func (s *Server) lspStop(id uint32) error {
	s.lmu.Lock()
	ls := s.lsps[id]
	s.lmu.Unlock()
	if ls == nil {
		return nil
	}
	_ = ls.in.Close()
	return ls.cmd.Process.Kill()
}

// lspStopAll ends all servers. Each belongs to a page of the daemon, which
// is gone when the connection to the daemon ends.
func (s *Server) lspStopAll() {
	s.lmu.Lock()
	ids := make([]uint32, 0, len(s.lsps))
	for id := range s.lsps {
		ids = append(ids, id)
	}
	s.lmu.Unlock()
	for _, id := range ids {
		_ = s.lspStop(id)
	}
}
