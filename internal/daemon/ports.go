package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/scuq/jad/internal/guest"
	"github.com/scuq/jad/internal/peercred"
	"github.com/scuq/jad/internal/proto"
	"github.com/scuq/jad/internal/registry"
)

// TopicPorts is the topic of the ports of a repo: the ports that listen in
// the container and the forwards (ADR-023).
const TopicPorts = "ports" // + "/" + repo ID

// ForwardHeader names the forward of a request from the gateway: the repo
// ID, a dot, and the port in the container. Only the gateway sets it.
const ForwardHeader = "X-Jad-Forward"

// ErrNoForward reports a port without a forward.
var ErrNoForward = errors.New("the port has no forward: forward it in the Ports view first")

// errBadPort reports a port number out of range.
var errBadPort = fmt.Errorf("%w: the port must be from 1 to 65535", ErrFile)

// Forward is a port of the container that the daemon gives on 127.0.0.1 of
// the host.
type Forward struct {
	Port     int       `json:"port"`      // in the container
	HostPort int       `json:"host_port"` // on 127.0.0.1 of the host
	URL      string    `json:"url"`
	Created  time.Time `json:"created"`
}

// PortsState is the state of the ports of a repo.
type PortsState struct {
	Listening []proto.PortInfo `json:"listening"`
	Forwards  []Forward        `json:"forwards"`
	// Known is false while the guest has not reported its ports, as with
	// a guest of an older build.
	Known bool `json:"known"`
}

// forward is the daemon side of a Forward.
type forward struct {
	Forward
	ln net.Listener
}

// portState is the part of an instance for the ports. Its own lock keeps
// a slow dial from blocking the other state of the instance.
type portState struct {
	mu        sync.Mutex
	fwd       *net.UnixListener // fwd.sock; nil for a host repo
	listening []proto.PortInfo  // nil until the guest reports
	forwards  map[int]*forward
	pending   map[string]chan net.Conn // token to the dial that waits
}

// openFwd opens fwd.sock in the directory of the instance.
func (d *Daemon) openFwd(in *instance) error {
	sock := filepath.Join(in.dir, "fwd.sock")
	_ = os.Remove(sock) // a socket that an earlier daemon left
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		return err
	}
	in.ports.fwd = ln
	go d.fwdLoop(in, ln)
	return nil
}

// closePorts ends the forwards and the forward socket of an instance.
func (in *instance) closePorts() {
	p := &in.ports
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fwd != nil {
		_ = p.fwd.Close()
	}
	for _, f := range p.forwards {
		_ = f.ln.Close()
	}
	p.forwards = nil
	p.listening = nil
}

// fwdLoop accepts the connections of the guest on fwd.sock. As on ctl.sock,
// only process 1 of the container counts, and the first line must be the
// token of a dial that waits.
func (d *Daemon) fwdLoop(in *instance, ln *net.UnixListener) {
	for {
		c, err := ln.AcceptUnix()
		if err != nil {
			return
		}
		go func() {
			pid, _, err := peercred.Of(c)
			in.mu.Lock()
			want := in.pid
			in.mu.Unlock()
			if err != nil || want == 0 || pid != want {
				_ = c.Close()
				return
			}
			// io.ReadFull and not a bufio.Reader: a server that speaks first
			// can send its bytes directly after the token.
			buf := make([]byte, proto.PortTokenLen+1)
			_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
			if _, err := io.ReadFull(c, buf); err != nil || buf[len(buf)-1] != '\n' {
				_ = c.Close()
				return
			}
			_ = c.SetReadDeadline(time.Time{})
			in.ports.mu.Lock()
			ch := in.ports.pending[string(buf[:proto.PortTokenLen])]
			delete(in.ports.pending, string(buf[:proto.PortTokenLen]))
			in.ports.mu.Unlock()
			if ch == nil {
				_ = c.Close()
				return
			}
			ch <- c
		}()
	}
}

// instanceOf returns the instance of a repo with a connected guest.
func (d *Daemon) instanceOf(id string) (*instance, error) {
	if _, err := d.guest(id); err != nil {
		return nil, err
	}
	d.mu.Lock()
	in := d.inst[id]
	d.mu.Unlock()
	if in == nil {
		return nil, ErrNoGuest
	}
	return in, nil
}

// Ports returns the listening ports and the forwards of a repo.
func (d *Daemon) Ports(ctx context.Context, id string) (PortsState, error) {
	st := PortsState{Listening: []proto.PortInfo{}, Forwards: []Forward{}}
	r, ok := d.reg.Get(id)
	if !ok {
		return st, registry.ErrNotFound
	}
	if r.Host {
		return st, nil
	}
	in, err := d.instanceOf(id)
	if errors.Is(err, ErrNoGuest) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	in.ports.mu.Lock()
	known := in.ports.listening != nil
	in.ports.mu.Unlock()
	if !known {
		var list []proto.PortInfo
		c, err := d.guest(id)
		if err == nil {
			err = c.Call(ctx, proto.MPortList, nil, &list)
		}
		if err == nil && list != nil {
			in.ports.mu.Lock()
			in.ports.listening = list
			in.ports.mu.Unlock()
		}
	}
	in.ports.mu.Lock()
	defer in.ports.mu.Unlock()
	if in.ports.listening != nil {
		st.Known = true
		st.Listening = slices.Clone(in.ports.listening)
	}
	for _, f := range in.ports.forwards {
		st.Forwards = append(st.Forwards, f.Forward)
	}
	slices.SortFunc(st.Forwards, func(a, b Forward) int { return a.Port - b.Port })
	return st, nil
}

// portsEvent stores the ports that the guest reported.
func (d *Daemon) portsEvent(id string, list []proto.PortInfo) {
	d.mu.Lock()
	in := d.inst[id]
	d.mu.Unlock()
	if in == nil {
		return
	}
	if len(list) > 64 {
		list = list[:64]
	}
	for i := range list {
		list[i].Addr = clip(list[i].Addr, 128)
		list[i].Process = clip(list[i].Process, 64)
	}
	in.ports.mu.Lock()
	in.ports.listening = list
	in.ports.mu.Unlock()
	d.changed(TopicPorts + "/" + id)
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// AddForward gives a port of the container on 127.0.0.1 of the host.
// hostPort 0 takes the same port number, or else a free port. A forward
// ends with the container, with the daemon, or with RemoveForward.
func (d *Daemon) AddForward(ctx context.Context, id string, port, hostPort int) (Forward, error) {
	if port < 1 || port > 65535 || hostPort < 0 || hostPort > 65535 {
		return Forward{}, errBadPort
	}
	r, ok := d.reg.Get(id)
	if !ok {
		return Forward{}, registry.ErrNotFound
	}
	if r.Host {
		return Forward{}, fmt.Errorf("%w: its processes run on the host, so open http://127.0.0.1:%d", ErrHostRepo, port)
	}
	in, err := d.instanceOf(id)
	if err != nil {
		return Forward{}, err
	}
	in.ports.mu.Lock()
	defer in.ports.mu.Unlock()
	if in.ports.fwd == nil {
		return Forward{}, ErrNoGuest
	}
	if f := in.ports.forwards[port]; f != nil {
		return f.Forward, nil
	}
	want := hostPort
	if want == 0 {
		want = port
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(want)))
	if err != nil && hostPort == 0 {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return Forward{}, fmt.Errorf("listen on 127.0.0.1:%d of the host: %w", want, err)
	}
	hp := ln.Addr().(*net.TCPAddr).Port
	f := &forward{Forward: Forward{
		Port: port, HostPort: hp, URL: fmt.Sprintf("http://127.0.0.1:%d/", hp), Created: time.Now().UTC(),
	}, ln: ln}
	if in.ports.forwards == nil {
		in.ports.forwards = map[int]*forward{}
	}
	in.ports.forwards[port] = f
	go d.serveForward(id, in, f)
	d.record("user", "port.forward", id, map[string]any{"port": port, "host_port": hp}, nil)
	d.changed(TopicPorts + "/" + id)
	return f.Forward, nil
}

// RemoveForward ends the forward of a port. Its open connections end too.
func (d *Daemon) RemoveForward(id string, port int) error {
	if _, ok := d.reg.Get(id); !ok {
		return registry.ErrNotFound
	}
	d.mu.Lock()
	in := d.inst[id]
	d.mu.Unlock()
	if in == nil {
		return ErrNoForward
	}
	in.ports.mu.Lock()
	f := in.ports.forwards[port]
	delete(in.ports.forwards, port)
	in.ports.mu.Unlock()
	if f == nil {
		return ErrNoForward
	}
	_ = f.ln.Close()
	d.record("user", "port.unforward", id, map[string]any{"port": port, "host_port": f.HostPort}, nil)
	d.changed(TopicPorts + "/" + id)
	return nil
}

// serveForward pipes each connection on the host port to the port in the
// container until the listener closes.
func (d *Daemon) serveForward(id string, in *instance, f *forward) {
	var open sync.WaitGroup
	conns := map[net.Conn]bool{}
	var mu sync.Mutex
	defer func() {
		mu.Lock()
		for c := range conns {
			_ = c.Close()
		}
		mu.Unlock()
		open.Wait()
	}()
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		mu.Lock()
		conns[c] = true
		mu.Unlock()
		open.Add(1)
		go func() {
			defer open.Done()
			defer func() {
				mu.Lock()
				delete(conns, c)
				mu.Unlock()
				_ = c.Close()
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			u, err := d.dial(ctx, in, f.Port)
			cancel()
			if err != nil {
				d.log.Debug("port forward", "repo", id, "port", f.Port, "err", err)
				return
			}
			mu.Lock()
			conns[u] = true
			mu.Unlock()
			guest.Pipe(c, u)
			mu.Lock()
			delete(conns, u)
			mu.Unlock()
			_ = u.Close()
		}()
	}
}

// DialForward connects to a port of the container that has a forward.
func (d *Daemon) DialForward(ctx context.Context, id string, port int) (net.Conn, error) {
	d.mu.Lock()
	in := d.inst[id]
	d.mu.Unlock()
	if in == nil {
		return nil, ErrNoForward
	}
	in.ports.mu.Lock()
	f := in.ports.forwards[port]
	in.ports.mu.Unlock()
	if f == nil {
		return nil, ErrNoForward
	}
	return d.dial(ctx, in, port)
}

// dial asks the guest for a connection to port and waits for it on
// fwd.sock.
func (d *Daemon) dial(ctx context.Context, in *instance, port int) (net.Conn, error) {
	in.mu.Lock()
	c := in.client
	in.mu.Unlock()
	if c == nil {
		return nil, ErrNoGuest
	}
	b := make([]byte, proto.PortTokenLen/2)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)
	ch := make(chan net.Conn, 1)
	in.ports.mu.Lock()
	if in.ports.pending == nil {
		in.ports.pending = map[string]chan net.Conn{}
	}
	in.ports.pending[tok] = ch
	in.ports.mu.Unlock()
	defer func() {
		in.ports.mu.Lock()
		delete(in.ports.pending, tok)
		in.ports.mu.Unlock()
	}()
	if err := c.Call(ctx, proto.MPortDial, proto.PortDial{Port: port, Token: tok}, nil); err != nil {
		return nil, err
	}
	select {
	case u := <-ch:
		return u, nil
	case <-ctx.Done():
		// The guest can still connect: fwdLoop then finds no token and
		// closes the connection.
		return nil, ctx.Err()
	}
}

type ctxForward struct{}

type forwardTarget struct {
	repo string
	port int
}

// ForwardHandler serves the requests of the gateway for the forwards of
// this daemon. ForwardHeader names the forward. The dev server gets the
// Host localhost:PORT, as a browser on the host sends it.
func (d *Daemon) ForwardHandler() http.Handler {
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			t, _ := ctx.Value(ctxForward{}).(forwardTarget)
			return d.DialForward(ctx, t.repo, t.port)
		},
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     30 * time.Second,
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			t, _ := pr.In.Context().Value(ctxForward{}).(forwardTarget)
			// The URL host keeps the idle connections of each forward
			// apart. It is never resolved.
			pr.Out.URL.Scheme = "http"
			pr.Out.URL.Host = fmt.Sprintf("%s.%d.jad", t.repo, t.port)
			pr.Out.Host = "localhost:" + strconv.Itoa(t.port)
			pr.Out.Header.Del(ForwardHeader)
		},
		ModifyResponse: func(res *http.Response) error {
			t, _ := res.Request.Context().Value(ctxForward{}).(forwardTarget)
			if loc := res.Header.Get("Location"); loc != "" {
				res.Header.Set("Location", localPath(loc, t.port))
			}
			return nil
		},
		Transport: tr,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			t, _ := r.Context().Value(ctxForward{}).(forwardTarget)
			msg := fmt.Sprintf("jad: no connection to port %d in the container: %v", t.port, err)
			if errors.Is(err, ErrNoForward) {
				msg = "jad: " + err.Error()
			}
			http.Error(w, msg, http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		repo, p, _ := strings.Cut(r.Header.Get(ForwardHeader), ".")
		port, err := strconv.Atoi(p)
		if _, ok := d.reg.Get(repo); !ok || err != nil || port < 1 || port > 65535 {
			http.Error(w, "jad: no such forward", http.StatusNotFound)
			return
		}
		proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxForward{}, forwardTarget{repo, port})))
	})
}

// localPath turns a redirect of the dev server to its own address into a
// path, so the browser stays on the origin of the forward.
func localPath(loc string, port int) string {
	for _, h := range []string{"localhost", "127.0.0.1", "[::1]"} {
		for _, s := range []string{"http://", "https://"} {
			if rest, ok := strings.CutPrefix(loc, s+h+":"+strconv.Itoa(port)); ok && (rest == "" || strings.HasPrefix(rest, "/")) {
				return cmpOr(rest, "/")
			}
		}
	}
	return loc
}
