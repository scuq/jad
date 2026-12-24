package daemon

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/scuq/jad/internal/egress"
	"github.com/scuq/jad/internal/proto"
	"github.com/scuq/jad/internal/registry"
)

// TestSSHPort is the port of sshd in a test container. The user of the
// container cannot bind a port below 1024, so port 22 of the name of the
// test container leads to this port (ADR-024). A variable for the tests.
var TestSSHPort = 2222

// sshdArgv is the command of sshd with its configuration file. A variable
// for the tests.
var sshdArgv = func(config string) []string { return []string{"/usr/sbin/sshd", "-D", "-e", "-f", config} }

// TestLifetimes are the lifetimes of a test container. A test container
// always has an end.
var TestLifetimes = map[string]time.Duration{
	"15m": 15 * time.Minute, "1h": time.Hour, "4h": 4 * time.Hour, "8h": 8 * time.Hour,
}

// maxTestPorts caps the linked ports of a test container besides ssh.
const maxTestPorts = 16

// ErrBadTest reports a test container that cannot be made as asked.
var ErrBadTest = errors.New("test container")

// testWait is the time that a new test container has for its guest.
const testWait = 2 * time.Minute

// StartTest makes and starts a test container of the repo parent: a
// container of the same image with sshd, which only parent reaches, through
// ssh to its name and through ports. It ends after life.
// TestOptions are the choices for a new test container.
type TestOptions struct {
	Life   string // 15m, 1h, 4h, or 8h; "" for 1h
	Ports  []int  // the linked ports besides ssh
	Podman bool   // the podman mode (ADR-026)
}

func (d *Daemon) StartTest(ctx context.Context, parent string, o TestOptions) (registry.Repo, error) {
	p, ok := d.reg.Get(parent)
	if !ok {
		return registry.Repo{}, registry.ErrNotFound
	}
	if p.Host || p.TestOf != "" {
		return registry.Repo{}, fmt.Errorf("%w: only a container repo gets a test container", ErrBadTest)
	}
	dur, ok := TestLifetimes[cmpOr(o.Life, "1h")]
	if !ok {
		return registry.Repo{}, fmt.Errorf("%w: the lifetime must be 15m, 1h, 4h, or 8h", ErrBadTest)
	}
	ports, err := testPorts(o.Ports)
	if err != nil {
		return registry.Repo{}, err
	}
	name := d.testName(p)
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	dir := filepath.Join(d.opt.Paths.State, "tests", hex.EncodeToString(b), "work")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return registry.Repo{}, err
	}
	t, err := d.reg.AddTest(dir, name, parent, time.Now().Add(dur), ports, o.Podman)
	if err != nil {
		_ = os.RemoveAll(filepath.Dir(dir))
		return registry.Repo{}, err
	}
	d.record("user", "test.start", parent, map[string]any{"test": t.ID, "name": name, "until": t.Until, "ports": ports, "podman": o.Podman}, nil)
	if err := d.Start(ctx, t.ID); err != nil {
		_ = d.endTest(context.Background(), t.ID, "start failed")
		return registry.Repo{}, err
	}
	d.scheduleTest(t)
	go d.prepareTest(t.ID)
	return t, nil
}

// testPorts checks the linked ports of a test container.
func testPorts(ports []int) ([]int, error) {
	if len(ports) > maxTestPorts {
		return nil, fmt.Errorf("%w: at most %d ports", ErrBadTest, maxTestPorts)
	}
	out := []int{}
	for _, p := range ports {
		if p < 1 || p > 65535 || p == 22 {
			return nil, fmt.Errorf("%w: port %d: a port must be from 1 to 65535, and 22 is ssh already", ErrBadTest, p)
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out, nil
}

// testName returns a free name for a new test container of p: NAME-test,
// then NAME-test2, and so on.
func (d *Daemon) testName(p registry.Repo) string {
	base := cmpOr(registry.Slug(p.Name), "repo") + "-test"
	taken := map[string]bool{}
	for _, r := range d.reg.List() {
		taken[registry.Slug(r.Name)] = true
	}
	name := base
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s%d", base, i)
	}
	return name
}

// ExtendTest gives a test container a new end, counted from now.
func (d *Daemon) ExtendTest(id, life string) (registry.Repo, error) {
	dur, ok := TestLifetimes[life]
	if !ok {
		return registry.Repo{}, fmt.Errorf("%w: the lifetime must be 15m, 1h, 4h, or 8h", ErrBadTest)
	}
	t, err := d.reg.SetUntil(id, time.Now().Add(dur))
	if err != nil {
		return registry.Repo{}, err
	}
	d.scheduleTest(t)
	d.record("user", "test.extend", t.TestOf, map[string]any{"test": id, "until": t.Until}, nil)
	d.changed(TopicRepos)
	return t, nil
}

// EndTest stops and removes a test container now.
func (d *Daemon) EndTest(ctx context.Context, id string) error {
	t, ok := d.reg.Get(id)
	if !ok || t.TestOf == "" {
		return registry.ErrNotFound
	}
	return d.endTest(ctx, id, "user")
}

func (d *Daemon) endTest(ctx context.Context, id, why string) error {
	t, ok := d.reg.Get(id)
	if !ok {
		return nil
	}
	d.testMu.Lock()
	if tm := d.testTimers[id]; tm != nil {
		tm.Stop()
		delete(d.testTimers, id)
	}
	d.testMu.Unlock()
	_ = d.Stop(ctx, id)
	err := d.RemoveRepo(ctx, id, true)
	_ = os.RemoveAll(filepath.Dir(t.Path))
	d.unlinkTest(ctx, t)
	d.record("daemon", "test.end", t.TestOf, map[string]any{"test": id, "name": t.Name, "reason": why}, err)
	return err
}

// scheduleTest ends a test container at its end.
func (d *Daemon) scheduleTest(t registry.Repo) {
	d.testMu.Lock()
	defer d.testMu.Unlock()
	if d.testTimers == nil {
		d.testTimers = map[string]*time.Timer{}
	}
	if tm := d.testTimers[t.ID]; tm != nil {
		tm.Stop()
	}
	id := t.ID
	d.testTimers[id] = time.AfterFunc(time.Until(t.Until), func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_ = d.endTest(ctx, id, "end")
	})
}

// scheduleTests ends the test containers whose end passed while no daemon
// ran, and schedules the others.
func (d *Daemon) scheduleTests() {
	for _, r := range d.reg.List() {
		if r.TestOf == "" {
			continue
		}
		if _, ok := d.reg.Get(r.TestOf); !ok || !time.Now().Before(r.Until) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			_ = d.endTest(ctx, r.ID, "end")
			cancel()
			continue
		}
		d.scheduleTest(r)
	}
}

// testKeys returns the host key and the client key of a test container,
// as OpenSSH private keys, and makes them at the first call.
func (d *Daemon) testKeys(id string) (host, client []byte, err error) {
	dir := filepath.Join(d.opt.Paths.RepoState(id), "ssh")
	read := func(name string) ([]byte, error) {
		path := filepath.Join(dir, name)
		if b, err := os.ReadFile(path); err == nil {
			return b, nil
		}
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		blk, err := ssh.MarshalPrivateKey(priv, "jad test container")
		if err != nil {
			return nil, err
		}
		b := pem.EncodeToMemory(blk)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		return b, os.WriteFile(path, b, 0o600)
	}
	if host, err = read("host_ed25519"); err != nil {
		return nil, nil, err
	}
	client, err = read("client_ed25519")
	return host, client, err
}

func publicLine(key []byte) (string, error) {
	s, err := ssh.ParsePrivateKey(key)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(s.PublicKey()))), nil
}

// prepareTest waits for the guest of a new test container, writes the
// keys and the configuration of sshd, starts sshd, and gives the repo its
// ssh configuration.
func (d *Daemon) prepareTest(id string) {
	t, ok := d.reg.Get(id)
	if !ok {
		return
	}
	c, err := d.waitGuest(id, testWait)
	if err != nil {
		d.log.Warn("test container: the guest did not connect", "test", id)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	err = d.startSSHD(ctx, t, c)
	if err == nil {
		d.linkTest(ctx, t)
	}
	d.record("daemon", "test.sshd", t.TestOf, map[string]any{"test": id}, err)
}

func (d *Daemon) startSSHD(ctx context.Context, t registry.Repo, c interface {
	Call(context.Context, string, any, any) error
}) error {
	host, client, err := d.testKeys(t.ID)
	if err != nil {
		return err
	}
	pub, err := publicLine(client)
	if err != nil {
		return err
	}
	home, err := d.opt.Runtime.ImageHome(ctx, cmpOr(t.Image, d.opt.Image))
	if err != nil {
		return err
	}
	cfg := fmt.Sprintf(`# jad writes this file for the test container %s (ADR-024).
Port %d
ListenAddress 127.0.0.1
ListenAddress ::1
HostKey %s/.ssh/jad/host_ed25519
AuthorizedKeysFile %s/.ssh/jad/authorized_keys
PidFile none
UsePAM no
PasswordAuthentication no
KbdInteractiveAuthentication no
AllowTcpForwarding yes
`, t.Name, TestSSHPort, home, home)
	for _, f := range []proto.HomeWrite{
		{Path: ".ssh/jad/host_ed25519", Data: host},
		{Path: ".ssh/jad/authorized_keys", Data: []byte(pub + "\n")},
		{Path: ".ssh/jad/sshd_config", Data: []byte(cfg)},
	} {
		if err := c.Call(ctx, proto.MHomeWrite, f, nil); err != nil {
			return fmt.Errorf("write %s: %w", f.Path, err)
		}
	}
	var info proto.SessionInfo
	if err := c.Call(ctx, proto.MSessionStart, proto.SessionStart{
		Name: "sshd", Kind: "sshd", Argv: sshdArgv(home + "/.ssh/jad/sshd_config"),
		Cols: 120, Rows: 40,
	}, &info); err != nil {
		return fmt.Errorf("start sshd: %w", err)
	}
	d.term(t.ID, info.ID, true)
	d.changed(TopicSessions + "/" + t.ID)
	return nil
}

// linkTest writes the ssh configuration of the test container t into the
// home of its repo, if the guest of the repo is connected. The image
// includes ~/.ssh/jad/*.conf in the ssh configuration.
func (d *Daemon) linkTest(ctx context.Context, t registry.Repo) {
	c, err := d.guest(t.TestOf)
	if err != nil {
		return
	}
	host, client, err := d.testKeys(t.ID)
	if err != nil {
		return
	}
	hostPub, err := publicLine(host)
	if err != nil {
		return
	}
	conf := fmt.Sprintf(`# jad writes this file for the test container %[1]s until %[2]s (ADR-024).
Host %[1]s
    User jad
    HostKeyAlias %[1]s
    IdentityFile ~/.ssh/jad/%[1]s.key
    IdentitiesOnly yes
    UserKnownHostsFile ~/.ssh/jad/%[1]s.known_hosts
    StrictHostKeyChecking yes
`, t.Name, t.Until.Format(time.RFC3339))
	for _, f := range []proto.HomeWrite{
		{Path: ".ssh/jad/" + t.Name + ".key", Data: client},
		{Path: ".ssh/jad/" + t.Name + ".known_hosts", Data: []byte(t.Name + " " + hostPub + "\n")},
		{Path: ".ssh/jad/" + t.Name + ".conf", Data: []byte(conf)},
	} {
		if err := c.Call(ctx, proto.MHomeWrite, f, nil); err != nil {
			d.log.Warn("test container: write the ssh configuration of the repo", "test", t.ID, "err", err)
			return
		}
	}
}

// linkTests gives a repo whose guest connects the ssh configuration of
// each of its test containers.
func (d *Daemon) linkTests(repo string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, t := range d.reg.Tests(repo) {
		d.linkTest(ctx, t)
	}
}

// unlinkTest empties the ssh files of an ended test container in the home
// of its repo, so ssh to its name fails at once.
func (d *Daemon) unlinkTest(ctx context.Context, t registry.Repo) {
	c, err := d.guest(t.TestOf)
	if err != nil {
		return
	}
	for _, f := range []string{".conf", ".key", ".known_hosts"} {
		_ = c.Call(ctx, proto.MHomeWrite, proto.HomeWrite{Path: ".ssh/jad/" + t.Name + f, Data: []byte{}}, nil)
	}
}

// waitGuest waits until the guest of the repo connects.
func (d *Daemon) waitGuest(id string, wait time.Duration) (interface {
	Call(context.Context, string, any, any) error
}, error) {
	deadline := time.Now().Add(wait)
	for {
		c, err := d.guest(id)
		if err == nil {
			return c, nil
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// routeTest connects a name of a test container for the egress proxy of
// repo: port 22 leads to sshd, and each linked port to the same port. Only
// the repo of a test container reaches it.
func (d *Daemon) routeTest(ctx context.Context, repo, host string, port int) (net.Conn, bool, error) {
	host = strings.TrimSuffix(strings.ToLower(host), ".jad")
	for _, t := range d.reg.Tests(repo) {
		if registry.Slug(t.Name) != host {
			continue
		}
		to := port
		switch {
		case port == 22:
			to = TestSSHPort
		case !slices.Contains(t.TestPorts, port):
			return nil, true, egress.Refuse(fmt.Sprintf("port %d of the test container %s is not linked: link it in the Settings view", port, t.Name))
		}
		in, err := d.instanceOf(t.ID)
		if err != nil {
			return nil, true, fmt.Errorf("the test container %s does not run", t.Name)
		}
		c, err := d.dial(ctx, in, to)
		return c, true, err
	}
	return nil, false, nil
}
