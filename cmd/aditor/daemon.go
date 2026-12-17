package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/scuq/aditor/internal/daemon"
	"github.com/scuq/aditor/internal/paths"
	"github.com/scuq/aditor/internal/podman"
)

func cmdDaemon() int {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	p, err := paths.Resolve()
	if err != nil {
		return fail("%v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	// The control socket first: it also stops a second daemon.
	ln, err := daemon.ListenControl(p.DaemonSocket())
	if err != nil {
		return fail("%v", err)
	}
	d, err := daemon.New(daemon.Options{Paths: p, Runtime: podman.NewCLI(), Log: log})
	if err != nil {
		_ = ln.Close()
		return fail("%v", err)
	}
	if err := d.Reconcile(ctx); err != nil {
		log.Error("reconcile", "err", err)
	}
	srv := &http.Server{Handler: d.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("control socket", "err", err)
			stop()
		}
	}()
	_ = daemon.Notify("READY=1")
	log.Info("aditor daemon runs", "socket", p.DaemonSocket())

	<-ctx.Done()
	_ = daemon.Notify("STOPPING=1")
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(sctx)
	// The containers keep running. Their guests connect to the next daemon.
	d.Close()
	log.Info("aditor daemon stopped")
	return 0
}
