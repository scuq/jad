package egress

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"time"
)

// headTimeout bounds the wait for the request head of a client.
const headTimeout = 30 * time.Second

// Serve opens the proxy socket of one repo at path. Everything that arrives
// on it comes from the container of the repo: the socket is the identity.
func (m *Manager) Serve(repo, path string) (io.Closer, error) {
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go m.handle(repo, c)
		}
	}()
	return ln, nil
}

// handle serves one request: a CONNECT tunnel, or one plain HTTP request.
// A plain HTTP connection carries only one request, because a second request
// on the same connection could name a different host.
func (m *Manager) handle(repo string, c net.Conn) {
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(headTimeout))
	br := bufio.NewReader(c)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	_ = c.SetReadDeadline(time.Time{})

	var host string
	var port int
	if req.Method == http.MethodConnect {
		h, p, err := net.SplitHostPort(req.Host)
		if err == nil {
			port, err = parsePort(p)
		}
		if err == nil {
			host, err = normalizeHost(h, false)
		}
		if err != nil {
			reply(c, http.StatusBadRequest, "jad: CONNECT needs HOST:PORT")
			return
		}
	} else {
		if req.URL.Scheme != "http" || req.URL.Host == "" {
			reply(c, http.StatusBadRequest, "jad: the proxy takes CONNECT, or a request for an http:// URL")
			return
		}
		h, p := req.URL.Hostname(), cmpStr(req.URL.Port(), "80")
		if port, err = parsePort(p); err == nil {
			host, err = normalizeHost(h, false)
		}
		if err != nil {
			reply(c, http.StatusBadRequest, "jad: the URL has no valid host and port")
			return
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), m.opt.AskTimeout+15*time.Second)
	up, rule, err := m.connect(ctx, repo, host, port)
	cancel()
	if err != nil {
		var ref refusal
		if errors.As(err, &ref) {
			m.logConn(repo, LogEntry{Host: host, Port: port, Reason: ref.reason})
			reply(c, http.StatusForbidden, fmt.Sprintf("jad: %s:%d refused: %s", host, port, ref.reason))
		} else {
			m.logConn(repo, LogEntry{Host: host, Port: port, Rule: rule, Reason: err.Error()})
			reply(c, http.StatusBadGateway, "jad: "+err.Error())
		}
		return
	}
	defer up.Close()
	t := m.track(repo, rule, c, up)
	if t == nil {
		reply(c, http.StatusForbidden, fmt.Sprintf("jad: %s:%d refused: the rule ended", host, port))
		return
	}
	defer m.untrack(rule, t)
	m.logConn(repo, LogEntry{Host: host, Port: port, Allowed: true, Rule: rule})

	if req.Method == http.MethodConnect {
		if _, err := io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
			return
		}
		if n := br.Buffered(); n > 0 {
			b, _ := br.Peek(n)
			if _, err := up.Write(b); err != nil {
				return
			}
		}
		pipe(c, up)
		return
	}
	for _, h := range hopHeaders {
		req.Header.Del(h)
	}
	req.Header.Set("Connection", "close")
	req.Close = true
	if err := req.Write(up); err != nil {
		return
	}
	_, _ = io.Copy(c, up)
}

// hopHeaders are for the proxy, not for the server.
var hopHeaders = []string{
	"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authorization",
	"Proxy-Authenticate", "Te", "Trailer", "Upgrade",
}

func cmpStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func reply(c net.Conn, code int, msg string) {
	_, _ = fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Type: text/plain\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s\n",
		code, http.StatusText(code), len(msg)+1, msg)
}

// connect decides, resolves, checks the addresses, and dials the first
// address that answers. The proxy dials the address that it checked, so a
// second DNS answer cannot change the target.
func (m *Manager) connect(ctx context.Context, repo, host string, port int) (net.Conn, string, error) {
	if m.opt.Route != nil {
		if c, ok, err := m.opt.Route(ctx, repo, host, port); ok {
			return c, RouteRule, err
		}
	}
	rule, err := m.decide(ctx, repo, host, port)
	if err != nil {
		return nil, "", err
	}
	var addrs []netip.Addr
	if a, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{a}
	} else {
		rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		addrs, err = m.opt.Resolve(rctx, host)
		cancel()
		if err != nil {
			return nil, rule.ID, fmt.Errorf("cannot resolve %s: %w", host, err)
		}
	}
	local := m.opt.LocalAddrs()
	var ok []netip.Addr
	var why string
	for _, a := range addrs {
		if r := refused(a, rule.Private, local); r != "" {
			why = r
			continue
		}
		ok = append(ok, a.Unmap())
	}
	if len(ok) == 0 {
		return nil, rule.ID, refusal{fmt.Sprintf("%s resolves to %s", host, cmpStr(why, "no address"))}
	}
	var lastErr error
	for _, a := range ok {
		dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		c, err := m.opt.Dial(dctx, netip.AddrPortFrom(a, uint16(port)))
		cancel()
		if err == nil {
			return c, rule.ID, nil
		}
		lastErr = err
	}
	return nil, rule.ID, fmt.Errorf("cannot connect to %s:%d: %v", host, port, lastErr)
}

// tunnel is an open connection of a client and its upstream connection.
type tunnel struct {
	repo string
	a, b net.Conn
}

func (t *tunnel) close() {
	_ = t.a.Close()
	_ = t.b.Close()
}

// track registers a tunnel under its rule, so the end of the rule closes it.
// It returns nil if the rule ended after the decision.
func (m *Manager) track(repo, rule string, a, b net.Conn) *tunnel {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rules[rule]; !ok && rule != RouteRule && !slices.ContainsFunc(m.defaults, func(r Rule) bool { return r.ID == rule }) {
		return nil
	}
	t := &tunnel{repo: repo, a: a, b: b}
	if m.tunnels[rule] == nil {
		m.tunnels[rule] = map[*tunnel]struct{}{}
	}
	m.tunnels[rule][t] = struct{}{}
	return t
}

func (m *Manager) untrack(rule string, t *tunnel) {
	m.mu.Lock()
	delete(m.tunnels[rule], t)
	if len(m.tunnels[rule]) == 0 {
		delete(m.tunnels, rule)
	}
	m.mu.Unlock()
	m.notify() // the open count of the rule changed
}

func (m *Manager) takeTunnelsLocked(rule string) []*tunnel {
	var out []*tunnel
	for t := range m.tunnels[rule] {
		out = append(out, t)
	}
	delete(m.tunnels, rule)
	return out
}

// pipe copies both ways until both directions end, and passes a half-close
// on.
func pipe(a, b net.Conn) {
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(a, b)
		closeWrite(a)
		close(done)
	}()
	_, _ = io.Copy(b, a)
	closeWrite(b)
	<-done
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
		return
	}
	_ = c.Close()
}

// Port returns the port of a target for display: "*" for any port.
func Port(p int) string {
	if p == 0 {
		return "*"
	}
	return strconv.Itoa(p)
}

// RouteRule is the rule of the log entries and tunnels of Options.Route.
const RouteRule = "test-container"

// Refuse returns the error of a refusal for Options.Route.
func Refuse(reason string) error { return refusal{reason} }
