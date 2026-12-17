package guest

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

// A tunnel that the proxy closes ends Connect, also while stdin is open.
func TestConnectEndsWithTunnel(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "egress.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		req, _ := http.ReadRequest(bufio.NewReader(c))
		if req == nil || req.Method != "CONNECT" || req.Host != "example.com:22" {
			c.Close()
			return
		}
		_, _ = io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\nbanner\n")
		time.Sleep(100 * time.Millisecond)
		c.Close()
	}()
	stdin, _ := io.Pipe() // never ends
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- Connect(sock, "example.com", "22", stdin, &out) }()
	select {
	case err := <-done:
		if err != nil || out.String() != "banner\n" {
			t.Fatalf("Connect = %v, output %q", err, out.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Connect did not end with the tunnel")
	}
}
