package guest

import (
	"bytes"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/scuq/aditor/internal/proto"
)

func TestReadLsp(t *testing.T) {
	big := `{"x":"` + strings.Repeat("a", proto.MaxLspMsg) + `"}`
	var in bytes.Buffer
	for _, body := range []string{`{"jsonrpc":"2.0","id":1}`, big, "not json", `{"b":2}`} {
		in.WriteString("Content-Type: application/vscode-jsonrpc\r\ncontent-length: ")
		in.WriteString(strconv.Itoa(len(body)) + "\r\n\r\n" + body)
	}
	in.WriteString("Content-Length: x\r\n\r\n{}")
	var got []string
	readLsp(&in, func(b []byte) { got = append(got, string(b)) })
	if len(got) != 2 || got[0] != `{"jsonrpc":"2.0","id":1}` || got[1] != `{"b":2}` {
		t.Fatalf("messages = %q", got)
	}
}

func TestLspUnknownAndMissing(t *testing.T) {
	s, _ := workServer(t)
	if _, err := s.lspStart("cobol"); err == nil {
		t.Fatal("lspStart(cobol) worked")
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := s.lspStart("go"); err == nil || !strings.Contains(err.Error(), "gopls is not installed") {
		t.Fatalf("lspStart(go) without gopls: %v", err)
	}
	if err := s.lspSend(proto.LspMsg{ID: 9, Data: []byte(`{}`)}); err == nil {
		t.Fatal("lspSend to no server worked")
	}
}

func TestLspEcho(t *testing.T) {
	lspCommands["echo"] = []string{"cat"}
	t.Cleanup(func() { delete(lspCommands, "echo") })
	s, _ := workServer(t)
	a, b := net.Pipe()
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	s.conn.Store(&a)
	events := make(chan proto.Event, 4)
	go func() {
		for {
			typ, payload, err := proto.Read(b)
			if err != nil {
				return
			}
			var ev proto.Event
			if typ == proto.TEvent && json.Unmarshal(payload, &ev) == nil {
				events <- ev
			}
		}
	}()
	st, err := s.lspStart("echo")
	if err != nil || st.Command != "cat" {
		t.Fatalf("lspStart = %+v, %v", st, err)
	}
	if err := s.lspSend(proto.LspMsg{ID: st.ID, Data: []byte(`{"jsonrpc":"2.0","method":"x"}`)}); err != nil {
		t.Fatal(err)
	}
	ev := <-events
	var m proto.LspMsg
	if ev.Topic != proto.TopicLspMsg || json.Unmarshal(ev.Data, &m) != nil || m.ID != st.ID || string(m.Data) != `{"jsonrpc":"2.0","method":"x"}` {
		t.Fatalf("event = %s %s", ev.Topic, ev.Data)
	}
	if err := s.lspSend(proto.LspMsg{ID: st.ID, Data: []byte(`not json`)}); err == nil {
		t.Fatal("lspSend sent a message that is not JSON")
	}
	s.lspStopAll()
	ev = <-events
	if ev.Topic != proto.TopicLspExit {
		t.Fatalf("event after stop = %s", ev.Topic)
	}
}
