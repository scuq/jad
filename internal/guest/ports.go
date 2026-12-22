package guest

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/scuq/jad/internal/proto"
)

// portScan is the time between two scans of the listening ports. A dev
// server that starts shows in the workbench within this time.
const portScan = 2 * time.Second

// maxPorts caps the list of listening ports that the guest reports.
const maxPorts = 64

// portLoop sends the listening ports to the daemon each time they change,
// and after each new connection of the daemon.
func (s *Server) portLoop(done <-chan struct{}) {
	t := time.NewTicker(portScan)
	defer t.Stop()
	var last []proto.PortInfo
	var conn *net.Conn
	for {
		ports := s.ports()
		if c := s.conn.Load(); c != conn || !slices.Equal(ports, last) {
			if c != nil && s.send(proto.TEvent, portsEvent(ports)) == nil {
				last, conn = ports, c
			}
		}
		select {
		case <-done:
			return
		case <-t.C:
		}
	}
}

func portsEvent(ports []proto.PortInfo) []byte {
	raw, _ := json.Marshal(ports)
	b, _ := json.Marshal(proto.Event{Topic: proto.TopicPorts, Data: raw})
	return b
}

// ports returns the TCP ports that a process other than the guest listens
// on in the container. The container has its own network namespace, so
// /proc/net/tcp lists only its sockets. A guest on the host reports none.
func (s *Server) ports() []proto.PortInfo {
	if s.cfg.HostMode {
		return []proto.PortInfo{}
	}
	return listening("/proc", os.Getpid())
}

// listening reads the listening sockets of the net files below proc, and
// leaves out the sockets of the process self.
func listening(proc string, self int) []proto.PortInfo {
	inodes := map[string]int{} // socket inode to port
	addrs := map[int][]string{}
	for _, f := range []string{"net/tcp", "net/tcp6"} {
		for _, l := range readListen(filepath.Join(proc, f)) {
			inodes[l.inode] = l.port
			if !slices.Contains(addrs[l.port], l.addr) {
				addrs[l.port] = append(addrs[l.port], l.addr)
			}
		}
	}
	owners := socketOwners(proc, inodes)
	out := []proto.PortInfo{}
	for port, a := range addrs {
		if owners[port].pid == self {
			continue
		}
		out = append(out, proto.PortInfo{Port: port, Addr: strings.Join(a, ","), Process: owners[port].name})
	}
	slices.SortFunc(out, func(a, b proto.PortInfo) int { return a.Port - b.Port })
	if len(out) > maxPorts {
		out = out[:maxPorts]
	}
	return out
}

type listenSock struct {
	addr  string
	port  int
	inode string
}

// readListen returns the sockets in the state LISTEN (0A) of a file in the
// format of /proc/net/tcp.
func readListen(path string) []listenSock {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []listenSock
	sc := bufio.NewScanner(f)
	sc.Scan() // the header
	for sc.Scan() {
		fl := strings.Fields(sc.Text())
		if len(fl) < 10 || fl[3] != "0A" {
			continue
		}
		ipHex, portHex, ok := strings.Cut(fl[1], ":")
		port, err := strconv.ParseUint(portHex, 16, 16)
		ip := procIP(ipHex)
		if !ok || err != nil || port == 0 || ip == nil {
			continue
		}
		out = append(out, listenSock{addr: ip.String(), port: int(port), inode: fl[9]})
	}
	return out
}

// procIP decodes an address of /proc/net/tcp: each 32-bit word is in the
// byte order of the host, which is little-endian on amd64 and arm64.
func procIP(h string) net.IP {
	b, err := hex.DecodeString(h)
	if err != nil || (len(b) != 4 && len(b) != 16) {
		return nil
	}
	for i := 0; i < len(b); i += 4 {
		b[i], b[i+1], b[i+2], b[i+3] = b[i+3], b[i+2], b[i+1], b[i]
	}
	return net.IP(b)
}

type owner struct {
	pid  int
	name string
}

// socketOwners finds the process of each socket inode through the links
// in /proc/PID/fd. A process of another user is not readable and has no
// name in the result.
func socketOwners(proc string, inodes map[string]int) map[int]owner {
	out := map[int]owner{}
	if len(inodes) == 0 {
		return out
	}
	dirs, _ := os.ReadDir(proc)
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		fds, _ := os.ReadDir(filepath.Join(proc, d.Name(), "fd"))
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(proc, d.Name(), "fd", fd.Name()))
			ino, ok := strings.CutPrefix(link, "socket:[")
			if err != nil || !ok {
				continue
			}
			port, ok := inodes[strings.TrimSuffix(ino, "]")]
			if !ok {
				continue
			}
			if _, seen := out[port]; !seen {
				comm, _ := os.ReadFile(filepath.Join(proc, d.Name(), "comm"))
				out[port] = owner{pid: pid, name: strings.TrimSpace(string(comm))}
			}
		}
	}
	return out
}

// dialPort connects a port in the container to the forward socket of the
// daemon. The daemon gives the token, which names its waiting connection.
func (s *Server) dialPort(p proto.PortDial) error {
	if s.cfg.FwdSocket == "" {
		return errors.New("this guest forwards no ports")
	}
	if p.Port < 1 || p.Port > 65535 || len(p.Token) != proto.PortTokenLen {
		return errors.New("bad port or token")
	}
	var c net.Conn
	var err error
	// A dev server listens on 127.0.0.1, on ::1, or on both.
	for _, host := range []string{"127.0.0.1", "::1"} {
		if c, err = net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(p.Port)), 3*time.Second); err == nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("no process listens on port %d in the container", p.Port)
	}
	u, err := net.Dial("unix", s.cfg.FwdSocket)
	if err != nil {
		_ = c.Close()
		return err
	}
	if _, err := u.Write([]byte(p.Token + "\n")); err != nil {
		_ = c.Close()
		_ = u.Close()
		return err
	}
	go func() {
		defer c.Close()
		defer u.Close()
		Pipe(c, u)
	}()
	return nil
}
