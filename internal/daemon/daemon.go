// Package daemon is the jad daemon: it knows all repos, starts and stops their
// containers, and holds the connection to the guest of each container.
package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/scuq/jad/internal/audit"
	"github.com/scuq/jad/internal/egress"
	"github.com/scuq/jad/internal/folder"
	"github.com/scuq/jad/internal/fsutil"
	"github.com/scuq/jad/internal/guestbin"
	"github.com/scuq/jad/internal/guestclient"
	"github.com/scuq/jad/internal/paths"
	"github.com/scuq/jad/internal/peercred"
	"github.com/scuq/jad/internal/podman"
	"github.com/scuq/jad/internal/preview"
	"github.com/scuq/jad/internal/proto"
	"github.com/scuq/jad/internal/registry"
	"github.com/scuq/jad/internal/secret"
	"github.com/scuq/jad/internal/version"
)

// DefaultImage is the image that "jad image build" makes.
const DefaultImage = "localhost/jad:latest"

// Errors of the daemon.
var (
	ErrRunning = errors.New("the container of the repo runs: stop it first")
	ErrNoGuest = errors.New("the guest of the repo is not connected")
	ErrBadKind = errors.New("unknown session kind: use shell, claude, chat, or codex")
	ErrNoImage = errors.New("the image does not exist")
)

// Options configure a Daemon.
type Options struct {
	Paths   paths.Paths
	Runtime podman.Runtime
	Image   string // the image of a repo that names none; DefaultImage if empty
	Log     *slog.Logger
	// SessionDir is the directory where a session starts; WorkDir if empty.
	// Tests that run the guest on the host set it.
	SessionDir string
	// OnChange gets the topic prefix of each change, for the event socket.
	OnChange func(prefix string)
	// Mounter mounts the folder grants; folder.Unshare if nil.
	Mounter folder.Mounter
	// Host starts the guests of host repos (ADR-014); Systemd on Linux and
	// Launchd on macOS if nil (ADR-015).
	Host HostRunner
}

// Daemon is the state of the jad daemon.
type Daemon struct {
	opt       Options
	log       *slog.Logger
	reg       *registry.Store
	audit     *audit.Log
	egress    *egress.Manager
	secrets   *secret.Manager
	folders   *folder.Manager
	mounter   folder.Mounter
	foldMu    sync.Mutex // one change of the folder mounts at a time
	previews  *preview.Tokens
	lmu       sync.Mutex
	lsps      map[lspKey]*LSPConn
	guestPath string

	mu   sync.Mutex
	inst map[string]*instance   // by repo ID, for each started container
	ops  map[string]*sync.Mutex // serializes start, stop and remove of one repo

	tmu   sync.Mutex
	terms map[termKey]*termBuf // the output of each session

	fmu   sync.Mutex
	files map[string]*FileChanges // by repo

	fsIndex fsIndexCache

	loginMu   sync.Mutex
	logins    map[string]registry.Login // the logins for all repos, by agent
	runs      map[string]LoginRun       // the last login run, by agent
	runKeys   map[termKey]string        // the sessions of login runs that run, to their agent
	starting  map[string]int            // the login runs of each repo that StartLoginRun starts now
	cancelled map[termKey]bool          // the login runs that the user cancelled
	closing   map[termKey]bool          // the sessions that the user closed and that still run
	syncMu    sync.Mutex                // one copy of a login file at a time
	stop      chan struct{}             // closed by Close
	started   time.Time

	reopenMu   sync.Mutex             // the files of the open sessions
	testMu     sync.Mutex             // testTimers
	testTimers map[string]*time.Timer // the end of each test container
	jmu        sync.Mutex             // one scan or clean of the janitor at a time
	jlast      *JanitorReport         // the last report of the janitor
	stopOnce   sync.Once
	loopOnce   sync.Once
}

// instance is the daemon side of one container: the listener of ctl.sock
// and the connection of the guest.
type instance struct {
	repo      string
	container string
	dir       string
	ln        *net.UnixListener
	egress    io.Closer // the listener of egress.sock
	req       io.Closer // the listener of req.sock

	mu     sync.Mutex
	pid    int  // host process ID of process 1 of the container, or of the guest of a host repo
	host   bool // a host repo: container is the name of its systemd unit (ADR-014)
	client *guestclient.Client

	ports portState

	stopping atomic.Bool // Stop runs: the session list of the stop stays
}

// New opens the state and writes the guest binary. It starts no container.
func New(opt Options) (*Daemon, error) {
	opt.Image = cmpOr(opt.Image, DefaultImage)
	opt.SessionDir = cmpOr(opt.SessionDir, WorkDir)
	if opt.Host == nil {
		opt.Host = defaultHost(opt.Paths)
	}
	log := opt.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	for _, dir := range []string{opt.Paths.State, opt.Paths.Runtime} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return nil, err
		}
	}
	reg, err := registry.Open(opt.Paths.Registry(), opt.Paths.Home)
	if err != nil {
		return nil, err
	}
	au, err := audit.Open(opt.Paths.Audit())
	if err != nil {
		return nil, err
	}
	// The name holds the hash, so a new build never replaces the binary of
	// a container that runs.
	guestPath := opt.Paths.Guest(guestbin.Hash())
	if _, err := os.Stat(guestPath); err != nil {
		if err := fsutil.WriteAtomic(guestPath, guestbin.Binary, 0o755); err != nil {
			return nil, fmt.Errorf("write the guest binary: %w", err)
		}
	}
	d := &Daemon{
		opt: opt, log: log, reg: reg, audit: au, guestPath: guestPath,
		inst: map[string]*instance{}, ops: map[string]*sync.Mutex{},
		terms: map[termKey]*termBuf{}, previews: preview.NewTokens(), lsps: map[lspKey]*LSPConn{},
		stop: make(chan struct{}), runs: map[string]LoginRun{}, runKeys: map[termKey]string{}, starting: map[string]int{},
		cancelled: map[termKey]bool{}, closing: map[termKey]bool{}, started: time.Now(),
	}
	if err := d.loadLogins(); err != nil {
		return nil, err
	}
	// The manager drops the rules that ended while no daemon ran. No proxy
	// socket is open yet: Reconcile and Start open them.
	d.egress, err = egress.New(egress.Options{
		StatePath:    opt.Paths.EgressRules(),
		DefaultsPath: opt.Paths.EgressDefaults(),
		Audit:        d.record,
		Log:          log,
		Route: func(ctx context.Context, repo, host string, port int) (net.Conn, bool, error) {
			return d.routeTest(ctx, repo, host, port)
		},
		OnChange: func() { d.changed("egress") },
	})
	if err != nil {
		_ = au.Close()
		return nil, err
	}
	// Like the egress rules, the grants that ended are gone before a
	// request socket opens.
	d.mounter = opt.Mounter
	if d.mounter == nil {
		d.mounter = folder.Unshare{}
	}
	d.folders, err = folder.New(folder.Options{
		Path: opt.Paths.FolderGrants(), Home: opt.Paths.Home,
		Deny:  append(folder.DefaultDeny(opt.Paths.Home), opt.Paths.Config, opt.Paths.State, opt.Paths.Runtime),
		Audit: d.record,
		OnEnd: d.folderEnded,
	})
	if err != nil {
		d.egress.Close()
		_ = au.Close()
		return nil, err
	}
	d.secrets, err = secret.New(secret.Options{
		KeyPath:    opt.Paths.SecretKey(),
		StorePath:  opt.Paths.SecretStore(),
		GrantsPath: opt.Paths.SecretGrants(),
		Audit:      d.record,
		OnChange:   func() { d.changed("secrets") },
	})
	if err != nil {
		d.egress.Close()
		d.folders.Close()
		_ = au.Close()
		return nil, err
	}
	return d, nil
}

// Secrets returns the secret manager.
func (d *Daemon) Secrets() *secret.Manager { return d.secrets }

// Egress returns the egress manager.
func (d *Daemon) Egress() *egress.Manager { return d.egress }

// Reconcile finds the containers that run from an earlier daemon and opens
// their sockets, so their guests connect again. It does not stop a
// container: a container of an unknown repo stays, and the log tells why.
func (d *Daemon) Reconcile(ctx context.Context) error {
	list, err := d.opt.Runtime.List(ctx, map[string]string{podman.LabelManaged: "true"})
	if err != nil {
		return err
	}
	running := map[string]bool{}
	for _, c := range list {
		id := c.Labels[podman.LabelRepo]
		r, ok := d.reg.Get(id)
		if !ok {
			d.log.Warn("container of an unknown repo", "container", c.Name, "repo", id)
			continue
		}
		if c.State != "running" || c.Name != ContainerName(r) {
			continue
		}
		info, err := d.opt.Runtime.Inspect(ctx, c.Name)
		if err != nil || !info.Running {
			continue
		}
		if _, err := d.attach(id, c.Name, info.Pid); err != nil {
			d.log.Error("cannot open the sockets", "repo", id, "err", err)
			continue
		}
		running[id] = true
	}
	hosts, err := d.hostRunning(ctx)
	if err != nil {
		d.log.Error("host repos", "err", err)
	}
	for id := range hosts {
		r, ok := d.reg.Get(id)
		if !ok || !r.Host {
			d.log.Warn("unit of an unknown host repo", "unit", HostUnit(id))
			continue
		}
		run, pid, err := d.opt.Host.State(ctx, HostUnit(id))
		if err != nil || !run {
			continue
		}
		if _, err := d.attachHost(id, pid); err != nil {
			d.log.Error("cannot open the sockets", "repo", id, "err", err)
			continue
		}
		running[id] = true
	}
	d.egress.KeepStopRules(running)
	d.secrets.KeepStopGrants(running)
	d.folders.KeepStopGrants(running)
	// The mounts live as long as the user namespace of podman. Mount the
	// grants again for each container that runs.
	for id := range running {
		if !hosts[id] {
			_, _ = d.syncFolders(ctx, id)
		}
	}
	d.record("daemon", "daemon.start", "", map[string]any{"version": version.Version, "running": len(running)}, nil)
	d.loopOnce.Do(func() { go d.loginLoop() })
	go d.scheduleTests()
	return nil
}

// Close closes the sockets and the guest connections. The containers keep
// running, and their guests connect to the next daemon.
func (d *Daemon) Close() {
	d.stopOnce.Do(func() { close(d.stop) })
	d.mu.Lock()
	list := make([]*instance, 0, len(d.inst))
	for _, in := range d.inst {
		list = append(list, in)
	}
	d.mu.Unlock()
	for _, in := range list {
		_ = in.ln.Close()
		_ = in.egress.Close()
		_ = in.req.Close()
		in.mu.Lock()
		if in.client != nil {
			in.client.Close()
		}
		in.mu.Unlock()
	}
	d.egress.Close()
	d.secrets.Close()
	d.folders.Close()
	_ = d.audit.Close()
}

// lockRepo serializes the changes of one repo and returns the unlock.
func (d *Daemon) lockRepo(id string) func() {
	d.mu.Lock()
	m := d.ops[id]
	if m == nil {
		m = &sync.Mutex{}
		d.ops[id] = m
	}
	d.mu.Unlock()
	m.Lock()
	return m.Unlock
}

// Record writes an entry to the audit log.
func (d *Daemon) Record(actor, action, repo string, detail map[string]any, err error) {
	d.record(actor, action, repo, detail, err)
}

func (d *Daemon) record(actor, action, repo string, detail map[string]any, err error) {
	if aerr := d.audit.Record(actor, action, repo, detail, err); aerr != nil {
		d.log.Error("audit log", "err", aerr)
	}
}

// attach opens ctl.sock of the repo. The caller holds the repo lock.
func (d *Daemon) attach(id, container string, pid int) (*instance, error) {
	d.mu.Lock()
	in := d.inst[id]
	d.mu.Unlock()
	if in != nil {
		in.mu.Lock()
		in.pid = pid
		in.mu.Unlock()
		return in, nil
	}
	dir := d.opt.Paths.Instance(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	sock := filepath.Join(dir, "ctl.sock")
	_ = os.Remove(sock) // a socket that an earlier daemon left
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		return nil, err
	}
	esock := filepath.Join(dir, "egress.sock")
	_ = os.Remove(esock)
	eln, err := d.egress.Serve(id, esock)
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	rsock := filepath.Join(dir, "req.sock")
	_ = os.Remove(rsock)
	rln, err := d.secrets.Serve(id, rsock)
	if err != nil {
		_ = ln.Close()
		_ = eln.Close()
		return nil, err
	}
	in = &instance{repo: id, container: container, dir: dir, ln: ln, egress: eln, req: rln, pid: pid}
	if err := d.openFwd(in); err != nil {
		_ = ln.Close()
		_ = eln.Close()
		_ = rln.Close()
		return nil, err
	}
	d.mu.Lock()
	d.inst[id] = in
	d.mu.Unlock()
	go d.acceptLoop(in)
	return in, nil
}

// detach closes the socket of the repo and removes its directory. The
// caller holds the repo lock.
func (d *Daemon) detach(id string) {
	d.mu.Lock()
	in := d.inst[id]
	delete(d.inst, id)
	d.mu.Unlock()
	if in == nil {
		return
	}
	_ = in.ln.Close()
	_ = in.egress.Close()
	_ = in.req.Close()
	in.closePorts()
	in.mu.Lock()
	c := in.client
	in.client = nil
	in.mu.Unlock()
	if c != nil {
		c.Close()
	}
	_ = os.RemoveAll(in.dir)
	d.dropTerms(id, nil)
	d.dropFiles(id)
	d.dropLSP(id, nil)
}

func (d *Daemon) setPid(id string, pid int) {
	d.mu.Lock()
	in := d.inst[id]
	d.mu.Unlock()
	if in != nil {
		in.mu.Lock()
		in.pid = pid
		in.mu.Unlock()
	}
}

func (d *Daemon) acceptLoop(in *instance) {
	for {
		conn, err := in.ln.AcceptUnix()
		if err != nil {
			return
		}
		go d.handshake(in, conn)
	}
}

// handshake accepts a connection only from process 1 of the container. A
// different process in the container can also reach the socket, and the
// kernel, not the peer, gives the process ID.
func (d *Daemon) handshake(in *instance, conn *net.UnixConn) {
	pid, _, err := peercred.Of(conn)
	if err != nil {
		_ = conn.Close()
		return
	}
	in.mu.Lock()
	want := in.pid
	in.mu.Unlock()
	if pid != want {
		// The guest can dial before the daemon knows its process ID. Ask
		// podman or systemd one time.
		if p := d.peerPid(in); p != 0 {
			want = p
			in.mu.Lock()
			in.pid = want
			in.mu.Unlock()
		}
	}
	if want == 0 || pid != want {
		d.record("daemon", "guest.refused", in.repo, map[string]any{
			"peer_pid": pid, "container_pid": want, "reason": "not process 1 of the container",
		}, nil)
		_ = conn.Close()
		return
	}
	c, err := guestclient.New(conn, &handler{d: d, repo: in.repo})
	if err != nil {
		d.log.Warn("guest handshake", "repo", in.repo, "err", err)
		_ = conn.Close()
		return
	}
	if c.Hello.Proto != version.Proto {
		d.record("daemon", "guest.refused", in.repo, map[string]any{
			"proto": c.Hello.Proto, "reason": "other protocol version: restart the container",
		}, nil)
		c.Close()
		return
	}
	if len(c.Hello.Version) > 64 {
		c.Hello.Version = c.Hello.Version[:64]
	}
	in.mu.Lock()
	old := in.client
	in.client = c
	in.mu.Unlock()
	if old != nil {
		old.Close()
	}
	d.log.Info("guest connected", "repo", in.repo, "version", c.Hello.Version)
	d.changed(TopicRepos)
	go d.resync(in.repo, c)
	go d.linkTests(in.repo)
	// The files can have changed while no guest was connected.
	d.fileChanged(in.repo, proto.FsChange{All: true})
	err = c.Serve()
	in.mu.Lock()
	if in.client == c {
		in.client = nil
	}
	in.mu.Unlock()
	// The guest ends its language servers with the connection.
	d.dropLSP(in.repo, c)
	d.log.Info("guest disconnected", "repo", in.repo, "err", err)
	d.changed(TopicRepos)
}

// handler gets what a guest sends. All of it is untrusted input.
type handler struct {
	d    *Daemon
	repo string
}

func (h *handler) Term(session uint32, data []byte) {
	if b := h.d.term(h.repo, session, true); b != nil {
		b.write(data)
	}
}

func (h *handler) Event(ev proto.Event) {
	if ev.Topic == proto.TopicLspMsg || ev.Topic == proto.TopicLspExit {
		h.d.lspEvent(h.repo, ev)
		return
	}
	if ev.Topic == proto.TopicFsChange {
		var c proto.FsChange
		if json.Unmarshal(ev.Data, &c) == nil {
			h.d.fileChanged(h.repo, c)
		}
		return
	}
	if ev.Topic == proto.TopicPorts {
		var list []proto.PortInfo
		if json.Unmarshal(ev.Data, &list) == nil && list != nil {
			h.d.portsEvent(h.repo, list)
		}
		return
	}
	if ev.Topic == proto.TopicSessionMeta {
		h.d.changed(TopicSessions + "/" + h.repo)
		h.d.sessionsChanged(h.repo)
		return
	}
	if ev.Topic != proto.TopicSessionExit {
		return
	}
	var info proto.SessionInfo
	if json.Unmarshal(ev.Data, &info) != nil {
		return
	}
	if b := h.d.term(h.repo, info.ID, false); b != nil {
		b.exit(info.ExitCode)
	}
	h.d.record("guest", "session.exit", h.repo, map[string]any{"session": info.ID, "exit_code": info.ExitCode}, nil)
	h.d.sessionsChanged(h.repo)
	if h.d.takeClosing(h.repo, info.ID) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			h.d.removeSession(ctx, h.repo, info.ID)
		}()
	}
	if agent, ok := h.d.takeRun(h.repo, info.ID); ok {
		go h.d.finishLoginRun(h.repo, info.ID, agent, info.ExitCode)
	} else if strings.HasPrefix(info.Kind, "login-") && !h.d.loginStarting(h.repo) {
		// A run from before a restart of the daemon: endStrayRuns. A run
		// that StartLoginRun starts now can end before it is in runKeys;
		// StartLoginRun ends that run itself.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			h.d.removeSession(ctx, h.repo, info.ID)
		}()
	}
	if info.Kind == "codex" {
		// Codex can have refreshed its login during the session.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			h.d.pullLogin(ctx, h.repo)
		}()
	}
	h.d.changed(TopicSessions + "/" + h.repo)
}

// GuestStatus is the state of the connection to a guest.
type GuestStatus struct {
	Connected bool   `json:"connected"`
	Version   string `json:"version,omitempty"`
}

// RepoStatus is a repo with the state of its container.
type RepoStatus struct {
	registry.Repo
	State     string      `json:"state"` // stopped, or the podman state of the container
	Container string      `json:"container,omitempty"`
	Guest     GuestStatus `json:"guest"`
	// RunGitMode is the git mode of the container, if one exists. It
	// differs from GitMode after a change until the next start.
	RunGitMode registry.GitMode `json:"run_git_mode,omitempty"`
	// RunSkills is on or off for a container, as it started; empty for a
	// container of an older jad.
	RunSkills string `json:"run_skills,omitempty"`
	// GuestOld reports a container or a host unit that runs another
	// jad-guest than this daemon, from an older build. Such a guest can
	// refuse newer chat ops.
	GuestOld bool `json:"guest_old,omitempty"`
}

// Status returns all repos with the state of their containers.
func (d *Daemon) Status(ctx context.Context) ([]RepoStatus, error) {
	list, err := d.opt.Runtime.List(ctx, map[string]string{podman.LabelManaged: "true"})
	if err != nil {
		return nil, err
	}
	byName := map[string]podman.Container{}
	for _, c := range list {
		byName[c.Name] = c
	}
	hosts, err := d.hostRunning(ctx)
	if err != nil {
		return nil, err
	}
	out := []RepoStatus{}
	for _, r := range d.reg.List() {
		st := RepoStatus{Repo: r, State: "stopped"}
		if r.Host {
			if hosts[r.ID] {
				st.State, st.Container = "running", HostUnit(r.ID)
				// A unit runs on through a restart of the daemon, with the
				// guest of the build that started it.
				if p, err := d.opt.Host.Program(ctx, HostUnit(r.ID)); err == nil && p != "" {
					st.GuestOld = p != d.guestPath
				}
			}
		} else if c, ok := byName[ContainerName(r)]; ok && c.Labels[podman.LabelRepo] == r.ID {
			st.State, st.Container = c.State, c.Name
			st.RunGitMode = registry.GitMode(c.Labels[podman.LabelGitMode])
			st.RunSkills = c.Labels[podman.LabelSkills]
			st.GuestOld = c.Labels[podman.LabelGuest] != guestbin.Hash()
		}
		d.mu.Lock()
		in := d.inst[r.ID]
		d.mu.Unlock()
		if in != nil {
			in.mu.Lock()
			if in.client != nil {
				st.Guest = GuestStatus{Connected: true, Version: in.client.Hello.Version}
			}
			in.mu.Unlock()
		}
		out = append(out, st)
	}
	return out, nil
}

// StatusOf returns the status of one repo.
func (d *Daemon) StatusOf(ctx context.Context, id string) (RepoStatus, error) {
	all, err := d.Status(ctx)
	if err != nil {
		return RepoStatus{}, err
	}
	for _, st := range all {
		if st.ID == id {
			return st, nil
		}
	}
	return RepoStatus{}, registry.ErrNotFound
}

// AddRepo registers a directory as a container repo.
func (d *Daemon) AddRepo(path string) (registry.Repo, bool, error) { return d.AddRepoAs(path, false) }

// AddRepoAs registers a directory, with host as a host repo (ADR-014).
func (d *Daemon) AddRepoAs(path string, host bool) (registry.Repo, bool, error) {
	if _, none := d.opt.Runtime.(podman.None); none && !host {
		return registry.Repo{}, false, podman.ErrNoContainers
	}
	r, created, err := d.reg.AddAs(path, host)
	if created {
		d.record("user", "repo.add", r.ID, map[string]any{"path": r.Path, "host": host}, nil)
		d.changed(TopicRepos)
	}
	return r, created, err
}

// RemoveRepo unregisters a repo whose container does not run. With volumes,
// it also removes the home volume and the scratch directory of the repo.
// The directory of the repo stays.
func (d *Daemon) RemoveRepo(ctx context.Context, id string, volumes bool) error {
	defer d.lockRepo(id)()
	r, ok := d.reg.Get(id)
	if !ok {
		return registry.ErrNotFound
	}
	if r.Host {
		running, _, err := d.opt.Host.State(ctx, HostUnit(id))
		if err != nil {
			return err
		}
		if running {
			return ErrRunning
		}
	} else {
		name := ContainerName(r)
		info, err := d.opt.Runtime.Inspect(ctx, name)
		switch {
		case err == nil && info.Running:
			return ErrRunning
		case err == nil:
			if err := d.opt.Runtime.Remove(ctx, name); err != nil {
				return err
			}
		case !errors.Is(err, podman.ErrNotFound):
			return err
		}
	}
	// The test containers of the repo end with it (ADR-024).
	for _, t := range d.reg.Tests(id) {
		_ = d.endTest(ctx, t.ID, "repo removed")
	}
	var err error
	d.detach(id)
	if err := d.reg.Remove(id); err != nil {
		return err
	}
	d.egress.RemoveRepo(id)
	d.secrets.RemoveRepo(id)
	d.folders.RemoveRepo(id)
	d.previews.DropRepo(id)
	d.foldMu.Lock()
	_ = d.mounter.Unmount(ctx, d.opt.Paths.Folders(id))
	d.foldMu.Unlock()
	if volumes {
		if !r.Host {
			err = d.opt.Runtime.VolumeRemove(ctx, HomeVolume(id))
		}
		if rerr := os.RemoveAll(d.opt.Paths.RepoState(id)); err == nil {
			err = rerr
		}
	}
	d.record("user", "repo.remove", id, map[string]any{"path": r.Path, "volumes": volumes}, err)
	d.changed(TopicRepos)
	d.changed("egress")
	return err
}

// Start starts the container of the repo. If it runs, Start only makes sure
// that its socket is open.
func (d *Daemon) Start(ctx context.Context, id string) error {
	defer d.lockRepo(id)()
	r, ok := d.reg.Get(id)
	if !ok {
		return registry.ErrNotFound
	}
	if r.Host {
		return d.startHost(ctx, r)
	}
	rt := d.opt.Runtime
	name := ContainerName(r)
	info, err := rt.Inspect(ctx, name)
	switch {
	case err == nil && info.Running:
		_, err := d.attach(id, name, info.Pid)
		return err
	case err == nil:
		// A stopped container has an old spec. The state that must stay is
		// in the volumes and the scratch directory.
		if err := rt.Remove(ctx, name); err != nil {
			return err
		}
	case !errors.Is(err, podman.ErrNotFound):
		return err
	}

	image := cmpOr(r.Image, d.opt.Image)
	exists, err := rt.ImageExists(ctx, image)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("%w: %s (run 'jad image build')", ErrNoImage, image)
	}
	home, err := rt.ImageHome(ctx, image)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d.opt.Paths.Scratch(id), 0o700); err != nil {
		return err
	}
	// The folder directory must be a shared mount before the container
	// mounts it, or no later grant reaches the container.
	if _, err := d.syncFolders(ctx, id); err != nil {
		return fmt.Errorf("folder mounts: %w", err)
	}
	spec, err := d.spec(r, name, image, home)
	if err != nil {
		return err
	}
	argv, err := spec.Argv()
	if err != nil {
		return err
	}
	// The socket must exist before the guest starts.
	if _, err := d.attach(id, name, 0); err != nil {
		return err
	}
	if err := rt.Create(ctx, argv); err != nil {
		d.detach(id)
		d.record("user", "repo.start", id, map[string]any{"image": image}, err)
		return err
	}
	if info, err := rt.Inspect(ctx, name); err == nil {
		d.setPid(id, info.Pid)
	}
	d.record("user", "repo.start", id, map[string]any{"container": name, "image": image}, nil)
	d.changed(TopicRepos)
	go d.reopen(id)
	return nil
}

// Stop stops and removes the container of the repo. The guest ends all
// sessions first.
func (d *Daemon) Stop(ctx context.Context, id string) error {
	defer d.lockRepo(id)()
	r, ok := d.reg.Get(id)
	if !ok {
		return registry.ErrNotFound
	}
	name := ContainerName(r)
	d.saveReopen(ctx, id)
	d.mu.Lock()
	if in := d.inst[id]; in != nil {
		in.stopping.Store(true)
	}
	d.mu.Unlock()
	var err error
	if r.Host {
		name = HostUnit(id)
		err = d.opt.Host.Stop(ctx, name)
	} else {
		err = d.opt.Runtime.Stop(ctx, name, 10*time.Second)
		if err == nil {
			err = d.opt.Runtime.Remove(ctx, name)
		}
	}
	d.detach(id)
	d.egress.EndRepo(id)
	d.secrets.EndRepo(id)
	d.folders.EndRepo(id)
	d.previews.DropRepo(id)
	d.record("user", "repo.stop", id, map[string]any{"container": name}, err)
	d.changed(TopicRepos)
	d.changed(TopicSessions + "/" + id)
	return err
}

func (d *Daemon) guest(id string) (*guestclient.Client, error) {
	if _, ok := d.reg.Get(id); !ok {
		return nil, registry.ErrNotFound
	}
	d.mu.Lock()
	in := d.inst[id]
	d.mu.Unlock()
	if in == nil {
		return nil, ErrNoGuest
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.client == nil {
		return nil, ErrNoGuest
	}
	return in.client, nil
}

// Sessions returns the sessions of the repo.
func (d *Daemon) Sessions(ctx context.Context, id string) ([]proto.SessionInfo, error) {
	c, err := d.guest(id)
	if err != nil {
		return nil, err
	}
	list := []proto.SessionInfo{}
	err = c.Call(ctx, proto.MSessionList, nil, &list)
	return list, err
}

// closeKill is the time from SIGHUP to SIGKILL for a session that the
// user closes.
var closeKill = 5 * time.Second

// CloseSession closes a session of the repo. An exited session goes at
// once. A running session gets SIGHUP, as a closed terminal does, and
// SIGKILL after closeKill; its exit removes it.
func (d *Daemon) CloseSession(ctx context.Context, repo string, id uint32) (err error) {
	defer func() { d.record("user", "session.close", repo, map[string]any{"session": id}, err) }()
	list, err := d.Sessions(ctx, repo)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(s proto.SessionInfo) bool { return s.ID == id })
	if i < 0 {
		return ErrNoSession
	}
	if !list[i].Running {
		d.removeSession(ctx, repo, id)
		return nil
	}
	c, err := d.guest(repo)
	if err != nil {
		return err
	}
	k := termKey{repo, id}
	d.loginMu.Lock()
	d.closing[k] = true
	d.loginMu.Unlock()
	if err := c.Call(ctx, proto.MSessionSignal, proto.SessionSignal{ID: id, Signal: int(syscall.SIGHUP)}, nil); err != nil {
		d.takeClosing(repo, id)
		return err
	}
	time.AfterFunc(closeKill, func() {
		d.loginMu.Lock()
		still := d.closing[k]
		d.loginMu.Unlock()
		if !still {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = c.Call(ctx, proto.MSessionSignal, proto.SessionSignal{ID: id, Signal: int(syscall.SIGKILL)}, nil)
	})
	return nil
}

// takeClosing reports if the user closed the session, and forgets it.
func (d *Daemon) takeClosing(repo string, id uint32) bool {
	k := termKey{repo, id}
	d.loginMu.Lock()
	defer d.loginMu.Unlock()
	ok := d.closing[k]
	delete(d.closing, k)
	return ok
}

// sessionArgv are the commands of the session kinds.
var sessionArgv = map[string][]string{
	"shell":  {"bash", "-l"},
	"claude": {"claude"},
	"chat":   {"claude"}, // the guest adds the stream-json flags (ADR-010)
	"codex":  {"codex"},
}

// sessionAgent is the agent whose login a session kind gets.
func sessionAgent(kind string) string {
	if kind == "chat" {
		return "claude"
	}
	return kind
}

// errResume is a bad resume of a session: a 400 with its own message.
type errResume struct {
	msg  string
	base error
}

func (e errResume) Error() string { return e.msg }
func (e errResume) Unwrap() error { return e.base }

// chatID is the form of the id of a past chat of Claude Code.
var chatID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// StartSession starts a session of a kind in the container of the repo. A
// chat with resume continues the past chat of that id (ADR-011).
func (d *Daemon) StartSession(ctx context.Context, id, kind string, cols, rows uint16, resume string) (info proto.SessionInfo, err error) {
	if resume != "" {
		defer func() {
			detail := map[string]any{"session": info.ID}
			if chatID.MatchString(resume) {
				detail["resume"] = resume // the audit log gets no other text of the browser
			}
			d.record("user", "chat.resume", id, detail, err)
		}()
		if !sessionResumes(kind) {
			return proto.SessionInfo{}, errResume{"resume needs kind chat, claude, or codex", ErrBadKind}
		}
		if !chatID.MatchString(resume) {
			return proto.SessionInfo{}, errResume{"resume: not the id of a past chat", registry.ErrBadPath}
		}
	}
	argv, ok := sessionArgv[kind]
	if !ok {
		return proto.SessionInfo{}, ErrBadKind
	}
	// The guest resumes a chat itself (ADR-011). A terminal UI gets the id
	// on its command line.
	chatResume := resume
	switch {
	case resume != "" && kind == "claude":
		argv, chatResume = append(slices.Clone(argv), "--resume", resume), ""
	case resume != "" && kind == "codex":
		argv, chatResume = append(slices.Clone(argv), "resume", resume), ""
	}
	r, ok := d.reg.Get(id)
	if !ok {
		return proto.SessionInfo{}, registry.ErrNotFound
	}
	c, err := d.guest(id)
	if err != nil {
		return proto.SessionInfo{}, err
	}
	detail := map[string]any{"kind": kind}
	if m := r.StartChatMode(); kind == "chat" && m != "default" {
		// Claude Code names the default mode manual on its command line.
		argv = append(slices.Clone(argv), "--permission-mode", m)
		detail["mode"] = m
	}
	env, login, err := d.prepareLogin(ctx, c, r, sessionAgent(kind))
	if err != nil {
		d.record("user", "session.start", id, detail, err)
		return proto.SessionInfo{}, err
	}
	if login != "" {
		detail["login"] = login
	}
	err = c.Call(ctx, proto.MSessionStart, proto.SessionStart{
		Name: kind, Kind: kind, Argv: argv, Env: env, Dir: d.sessionDir(r), Cols: cols, Rows: rows, Resume: chatResume,
	}, &info)
	var re *guestclient.RemoteError
	if err != nil && chatResume != "" && errors.As(err, &re) {
		err = fmt.Errorf("%w: %w", ErrChat, err) // a missing or open past chat
	}
	detail["session"] = info.ID
	d.record("user", "session.start", id, detail, err)
	if err == nil {
		d.term(id, info.ID, true)
		d.changed(TopicSessions + "/" + id)
	}
	return info, err
}

// sessionDir is the directory where a session of the repo starts: the repo
// itself for a host repo, else the work directory of the container.
func (d *Daemon) sessionDir(r registry.Repo) string {
	if r.Host {
		return r.Path
	}
	return d.opt.SessionDir
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
