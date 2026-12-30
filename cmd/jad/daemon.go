package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"os/user"
	"runtime"
	"syscall"
	"time"

	"github.com/scuq/jad/internal/auth"
	"github.com/scuq/jad/internal/daemon"
	"github.com/scuq/jad/internal/gateway"
	"github.com/scuq/jad/internal/pam"
	"github.com/scuq/jad/internal/paths"
	"github.com/scuq/jad/internal/podman"
	"github.com/scuq/jad/internal/preview"
	"github.com/scuq/jad/internal/realtime"
	"github.com/scuq/jad/internal/tlsca"
	"github.com/scuq/jad/internal/web"
)

const defaultListen = "127.0.0.1:7433"

// refreshInterval is how often the repo list goes out again, because a
// container can stop without the daemon.
const refreshInterval = 5 * time.Second

func cmdDaemon(args []string) int {
	fs := flag.NewFlagSet("daemon", flag.ContinueOnError)
	listen := fs.String("listen", defaultListen, "the loopback address and port of the web interface")
	service := fs.String("pam-service", "jad", "the PAM service of the password login")
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	addr, err := netip.ParseAddrPort(*listen)
	if err != nil || !addr.Addr().IsLoopback() || addr.Port() == 0 || addr.Port() == 65535 {
		return fail("--listen must be a loopback address and a port, for example %s", defaultListen)
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	// The state of aditor, the name of jad before ADR-012, moves first:
	// the local CA and the registry are in it.
	moved, err := paths.MigrateLegacy(p)
	for _, dir := range moved {
		log.Info("moved the directory of aditor", "from", dir)
	}
	if err != nil {
		return fail("move the directories of aditor: %v", err)
	}
	if !flagSet(fs, "pam-service") {
		*service = pamService(*service)
	}
	me, err := user.Current()
	if err != nil {
		return fail("%v", err)
	}
	ca, err := tlsca.Load(p.TLS())
	if err != nil {
		return fail("local CA: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	// The control socket first: it also stops a second daemon.
	ln, err := daemon.ListenControl(p.DaemonSocket())
	if err != nil {
		return fail("%v", err)
	}
	var d *daemon.Daemon
	hub := realtime.New(func(ctx context.Context, topic string) (any, error) { return d.Snapshot(ctx, topic) }, log)
	var rt podman.Runtime = podman.NewCLI()
	if runtime.GOOS == "darwin" {
		// macOS runs host repos only (ADR-015).
		rt = podman.None{}
	}
	d, err = daemon.New(daemon.Options{Paths: p, Runtime: rt, Log: log, OnChange: hub.Changed})
	if err != nil {
		_ = ln.Close()
		return fail("%v", err)
	}
	// A copy of a large home volume takes longer than the start timeout of
	// systemd: extend it while the move runs.
	moving := make(chan struct{})
	go func() {
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-moving:
				return
			case <-t.C:
				_ = daemon.Notify("EXTEND_TIMEOUT_USEC=60000000")
			}
		}
	}()
	err = d.MigrateLegacy(ctx)
	close(moving)
	if err != nil {
		log.Error("move the containers and volumes of aditor", "err", err)
	}
	if err := d.Reconcile(ctx); err != nil {
		log.Error("reconcile", "err", err)
	}
	audit := func(actor string) func(string, map[string]any, error) {
		return func(action string, detail map[string]any, err error) { d.Record(actor, action, "", detail, err) }
	}
	if runtime.GOOS == "linux" && gateway.Enabled() && !flagSet(fs, "listen") {
		return linkedDaemon(ctx, stop, d, hub, ln, p, log, audit)
	}
	wln, err := net.Listen("tcp", addr.String())
	if err != nil {
		d.Close()
		_ = ln.Close()
		return fail("web interface: %v", err)
	}

	port := int(addr.Port())
	// The previews have an origin of their own: the next port.
	paddr := netip.AddrPortFrom(addr.Addr(), addr.Port()+1)
	pln, err := net.Listen("tcp", paddr.String())
	if err != nil {
		_ = wln.Close()
		d.Close()
		_ = ln.Close()
		return fail("preview origin: %v", err)
	}
	psrv := &http.Server{
		Handler: preview.Handler(preview.Options{
			Tokens: d.Previews(), Files: d, Port: port + 1, UIPort: port, Log: log,
		}),
		TLSConfig:         ca.TLSConfig(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelDebug),
	}
	go func() {
		if err := psrv.ServeTLS(pln, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("preview origin", "err", err)
			stop()
		}
	}()
	sessions := auth.NewStore()
	wsrv := &http.Server{
		Handler: web.New(web.Options{
			Daemon: d, Hub: hub, Sessions: sessions, Limiter: auth.NewLimiter(),
			Login:      func(pw []byte) error { return pam.Authenticate(*service, "", me.Username, pw) },
			NoPassword: !pam.Available,
			User:       me.Username, Port: port, Log: log, Audit: audit("web"), FailDelay: 2 * time.Second,
		}),
		TLSConfig:         ca.TLSConfig(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// A browser that does not trust the CA yet fails each handshake.
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelDebug),
	}
	go func() {
		if err := wsrv.ServeTLS(wln, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("web interface", "err", err)
			stop()
		}
	}()
	go hub.Run(ctx)
	go refresh(ctx, hub)

	ctl := http.NewServeMux()
	ctl.Handle("/", d.Handler())
	ctl.Handle("POST /v1/login-ticket", web.TicketHandler(sessions, port, audit("user")))
	srv := &http.Server{Handler: ctl, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("control socket", "err", err)
			stop()
		}
	}()
	_ = daemon.Notify("READY=1")
	log.Info("jad daemon runs", "socket", p.DaemonSocket(), "web", "https://"+addr.String(),
		"ca", ca.CertPath(), "ca_sha256", ca.Fingerprint())

	<-ctx.Done()
	_ = daemon.Notify("STOPPING=1")
	// Ending the sessions closes the WebSockets, which Shutdown does not wait for.
	sessions.Close()
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = wsrv.Shutdown(sctx)
	_ = psrv.Shutdown(sctx)
	_ = srv.Shutdown(sctx)
	// The containers keep running. Their guests connect to the next daemon.
	d.Close()
	log.Info("jad daemon stopped")
	return 0
}

// refresh sends the repo list again each refreshInterval, because a
// container can stop without the daemon.
func refresh(ctx context.Context, hub *realtime.Hub) {
	t := time.NewTicker(refreshInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			hub.Changed(daemon.TopicRepos)
		}
	}
}

// linkedDaemon runs the daemon in the gateway mode (ADR-019): it opens no
// TCP port and serves the web interface and the previews over its link to
// the gateway.
func linkedDaemon(ctx context.Context, stop func(), d *daemon.Daemon, hub *realtime.Hub, ln net.Listener,
	p paths.Paths, log *slog.Logger, audit func(string) func(string, map[string]any, error)) int {
	ui := web.Linked(web.Options{Daemon: d, Hub: hub, Log: log, Audit: audit("web")})
	pv := preview.Handler(preview.Options{Tokens: d.Previews(), Files: d, Log: log, Linked: true})
	fwd := d.ForwardHandler()
	link := &gateway.Link{Path: gateway.LinkSocket, Log: log,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get(web.ForwardHeader) != "" {
				fwd.ServeHTTP(w, r)
				return
			}
			if r.Header.Get("X-Jad-Preview") != "" {
				pv.ServeHTTP(w, r)
				return
			}
			ui.ServeHTTP(w, r)
		})}
	go link.Run(ctx)
	go hub.Run(ctx)
	go refresh(ctx, hub)
	ctl := http.NewServeMux()
	ctl.Handle("/", d.Handler())
	ctl.Handle("POST /v1/login-ticket", link.TicketHandler(audit("user")))
	srv := &http.Server{Handler: ctl, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("control socket", "err", err)
			stop()
		}
	}()
	_ = daemon.Notify("READY=1")
	log.Info("jad daemon runs in the gateway mode", "socket", p.DaemonSocket(), "link", gateway.LinkSocket)
	<-ctx.Done()
	_ = daemon.Notify("STOPPING=1")
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(sctx)
	d.Close()
	log.Info("jad daemon stopped")
	return 0
}

// flagSet reports whether the command line set the flag name.
func flagSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

// pamService returns the PAM service of the password login. A host of
// aditor has /etc/pam.d/aditor: without /etc/pam.d/jad, that one stays in
// use (ADR-012).
func pamService(def string) string {
	if _, err := os.Stat("/etc/pam.d/" + def); err != nil {
		if _, err := os.Stat("/etc/pam.d/" + paths.LegacyName); err == nil {
			return paths.LegacyName
		}
	}
	return def
}
