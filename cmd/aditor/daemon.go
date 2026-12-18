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
	"syscall"
	"time"

	"github.com/scuq/aditor/internal/auth"
	"github.com/scuq/aditor/internal/daemon"
	"github.com/scuq/aditor/internal/pam"
	"github.com/scuq/aditor/internal/paths"
	"github.com/scuq/aditor/internal/podman"
	"github.com/scuq/aditor/internal/preview"
	"github.com/scuq/aditor/internal/realtime"
	"github.com/scuq/aditor/internal/tlsca"
	"github.com/scuq/aditor/internal/web"
)

const defaultListen = "127.0.0.1:7433"

// refreshInterval is how often the repo list goes out again, because a
// container can stop without the daemon.
const refreshInterval = 5 * time.Second

func cmdDaemon(args []string) int {
	fs := flag.NewFlagSet("daemon", flag.ContinueOnError)
	listen := fs.String("listen", defaultListen, "the loopback address and port of the web interface")
	service := fs.String("pam-service", "aditor", "the PAM service of the password login")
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
	d, err = daemon.New(daemon.Options{Paths: p, Runtime: podman.NewCLI(), Log: log, OnChange: hub.Changed})
	if err != nil {
		_ = ln.Close()
		return fail("%v", err)
	}
	if err := d.Reconcile(ctx); err != nil {
		log.Error("reconcile", "err", err)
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
	audit := func(actor string) func(string, map[string]any, error) {
		return func(action string, detail map[string]any, err error) { d.Record(actor, action, "", detail, err) }
	}
	wsrv := &http.Server{
		Handler: web.New(web.Options{
			Daemon: d, Hub: hub, Sessions: sessions, Limiter: auth.NewLimiter(),
			Login: func(pw []byte) error { return pam.Authenticate(*service, "", me.Username, pw) },
			User:  me.Username, Port: port, Log: log, Audit: audit("web"), FailDelay: 2 * time.Second,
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
	go func() {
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
	}()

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
	log.Info("aditor daemon runs", "socket", p.DaemonSocket(), "web", "https://"+addr.String(),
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
	log.Info("aditor daemon stopped")
	return 0
}
