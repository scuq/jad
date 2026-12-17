package guest

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
)

// Connect opens a tunnel to host and port through the egress socket and
// copies stdin and stdout through it. It is the ProxyCommand of ssh, for
// TCP that is not HTTP.
func Connect(sock, host, port string, stdin io.Reader, stdout io.Writer) error {
	c, err := net.Dial("unix", sock)
	if err != nil {
		return fmt.Errorf("no egress socket: %w", err)
	}
	defer c.Close()
	target := net.JoinHostPort(host, port)
	if _, err := fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target); err != nil {
		return err
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("%s: %s", resp.Status, msg)
	}
	// The end of stdin is a half-close: the answer can still arrive. The
	// end of the tunnel ends the command at once, also when stdin is open,
	// for example after the user revoked the rule.
	go func() {
		_, _ = io.Copy(c, stdin)
		if cw, ok := c.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}()
	_, err = io.Copy(stdout, br)
	return err
}
