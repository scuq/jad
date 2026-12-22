package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/scuq/jad/internal/auth"
	"github.com/scuq/jad/internal/daemon"
	"github.com/scuq/jad/internal/fsutil"
	"github.com/scuq/jad/internal/gateway"
	"github.com/scuq/jad/internal/loginhelper"
	"github.com/scuq/jad/internal/pam"
	"github.com/scuq/jad/internal/peercred"
	"github.com/scuq/jad/internal/tlsca"
	"github.com/scuq/jad/internal/web"
)

// cmdGateway runs the network gateway, or installs it (ADR-019).
func cmdGateway(args []string) int {
	if len(args) > 0 && args[0] == "install" {
		return cmdGatewayInstall(args[1:])
	}
	fs := flag.NewFlagSet("gateway", flag.ContinueOnError)
	conf := fs.String("config", gateway.ConfigPath, "the configuration file")
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	if runtime.GOOS != "linux" {
		return fail("the gateway runs on Linux only")
	}
	if os.Geteuid() == 0 {
		return fail("the gateway must not run as root: start jad-gateway.service")
	}
	cfg, err := gateway.Load(*conf)
	if err != nil {
		return fail("%v", err)
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	names, ips := hostNames(cfg)
	hosts := map[string]bool{}
	for _, n := range names {
		hosts[strings.ToLower(n)] = true
	}
	for _, ip := range ips {
		hosts[ip.String()] = true
	}
	var tlsConf *tls.Config
	caPEM := ""
	urlHost := "localhost"
	if cfg.Cert != "" {
		cert := &certFile{cert: cfg.Cert, key: cfg.Key}
		leaf, err := cert.load()
		if err != nil {
			return fail("certificate: %v", err)
		}
		for _, n := range leaf.DNSNames {
			hosts[strings.ToLower(n)] = true
		}
		if len(cfg.Hosts) > 0 {
			urlHost = cfg.Hosts[0]
		} else if len(leaf.DNSNames) > 0 {
			urlHost = leaf.DNSNames[0]
		}
		tlsConf = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: cert.get}
		hup := make(chan os.Signal, 1)
		signal.Notify(hup, syscall.SIGHUP)
		go func() {
			for range hup {
				if _, err := cert.load(); err != nil {
					log.Error("reload the certificate", "err", err)
				} else {
					log.Info("reloaded the certificate", "cert", cfg.Cert)
				}
			}
		}()
	} else {
		ca, dropped, err := tlsca.LoadFor(filepath.Join(gateway.StateDir, "tls"), names, ips)
		if err != nil {
			return fail("gateway CA: %v", err)
		}
		if len(dropped) > 0 {
			log.Warn("the CA of the gateway cannot sign these names: move "+filepath.Join(gateway.StateDir, "tls")+
				" away and restart, then trust the new CA", "names", strings.Join(dropped, ","))
		}
		b, err := os.ReadFile(ca.CertPath())
		if err != nil {
			return fail("gateway CA: %v", err)
		}
		caPEM = string(b)
		// A copy that each user can read, to trust it in a browser.
		if err := fsutil.WriteAtomic(filepath.Join(gateway.StateDir, "ca.pem"), b, 0o644); err != nil {
			log.Warn("copy the CA certificate", "err", err)
		}
		tlsConf = ca.TLSConfig()
	}
	port := cfg.Port()
	sessions := auth.NewStore()
	links := &gateway.Links{
		Sessions: sessions, CA: caPEM, Log: log,
		URL: "https://" + net.JoinHostPort(urlHost, strconv.Itoa(port)) + "/",
	}
	_ = os.Remove(gateway.LinkSocket)
	lln, err := net.Listen("unix", gateway.LinkSocket)
	if err != nil {
		return fail("link socket: %v", err)
	}
	// Each local user can connect: the gateway checks the user of each
	// link through the kernel.
	if err := os.Chmod(gateway.LinkSocket, 0o666); err != nil {
		return fail("link socket: %v", err)
	}
	go func() {
		if err := links.Serve(ctx, lln); err != nil {
			log.Error("link socket", "err", err)
			stop()
		}
	}()
	ui, pv := web.Gateway(web.GatewayOptions{
		Sessions: sessions, Links: links, Port: port, HSTS: cfg.Cert != "", Log: log,
		Login: func(ctx context.Context, u, pw, addr string) (auth.Owner, error) {
			return gateway.Login(ctx, gateway.LoginSocket, u, pw, addr)
		},
		Host: func(h string) bool { return hosts[h] },
	})
	fwd := web.GatewayForwards(web.GatewayOptions{Sessions: sessions, Links: links, Port: port, Log: log,
		Host: func(h string) bool { return hosts[h] }})
	host, _, _ := net.SplitHostPort(cfg.Listen)
	var srvs []*http.Server
	for i, h := range []http.Handler{ui, pv, fwd} {
		addr := net.JoinHostPort(host, strconv.Itoa(port+i))
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return fail("listen on %s: %v (a daemon of a user in the old mode can hold the port: restart it with 'systemctl --user restart jad')", addr, err)
		}
		srv := &http.Server{
			Handler: h, TLSConfig: tlsConf,
			ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute,
			ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelDebug),
		}
		srvs = append(srvs, srv)
		go func() {
			if err := srv.ServeTLS(ln, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Error("gateway", "addr", addr, "err", err)
				stop()
			}
		}()
	}
	_ = daemon.Notify("READY=1")
	log.Info("jad gateway runs", "listen", cfg.Listen, "link", gateway.LinkSocket, "url", links.URL)
	<-ctx.Done()
	_ = daemon.Notify("STOPPING=1")
	sessions.Close()
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, s := range srvs {
		_ = s.Shutdown(sctx)
	}
	return 0
}

// hostNames returns the names and addresses of the gateway: those of the
// configuration, the hostname, and the addresses of the interfaces, with
// no link-local address.
func hostNames(cfg gateway.Config) ([]string, []net.IP) {
	names := []string{"localhost"}
	ips := []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	add := func(h string) {
		if ip := net.ParseIP(h); ip != nil {
			if !slices.ContainsFunc(ips, ip.Equal) {
				ips = append(ips, ip)
			}
		} else if h != "" && !slices.Contains(names, strings.ToLower(h)) {
			names = append(names, strings.ToLower(h))
		}
	}
	for _, h := range cfg.Hosts {
		add(h)
	}
	if h, err := os.Hostname(); err == nil {
		add(h)
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
				add(n.IP.String())
			}
		}
	}
	return names, ips
}

// certFile is the certificate of the administrator. SIGHUP reads it again.
type certFile struct {
	cert, key string
	cur       atomic.Pointer[tls.Certificate]
}

func (c *certFile) load() (*x509.Certificate, error) {
	kp, err := tls.LoadX509KeyPair(c.cert, c.key)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(kp.Certificate[0])
	if err != nil {
		return nil, err
	}
	kp.Leaf = leaf
	c.cur.Store(&kp)
	return leaf, nil
}

func (c *certFile) get(*tls.ClientHelloInfo) (*tls.Certificate, error) { return c.cur.Load(), nil }

// cmdLoginHelper runs the login helper of the gateway as root, from the
// socket of jad-login.socket.
func cmdLoginHelper(args []string) int {
	fs := flag.NewFlagSet("login-helper", flag.ContinueOnError)
	service := fs.String("pam-service", "jad", "the PAM service of the login")
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return fail("the login helper runs as root on Linux, from jad-login.socket")
	}
	if !flagSet(fs, "pam-service") {
		*service = pamService(*service)
	}
	ln, err := socketListener()
	if err != nil {
		return fail("%v", err)
	}
	gw, err := gateway.UID(gateway.User)
	if err != nil {
		return fail("the user %s: %v", gateway.User, err)
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	err = loginhelper.Serve(ctx, ln, loginhelper.Options{
		Authenticate: func(u string, pw []byte) error { return pam.Authenticate(*service, "", u, pw) },
		Account: func(u string) (int, error) {
			uid, err := gateway.UID(u)
			if err != nil {
				return 0, err
			}
			_, err = gateway.Member(uid)
			return uid, err
		},
		Start: startUserDaemon,
		Peer: func(c net.Conn) error {
			_, uid, err := peercred.Of(c)
			if err != nil {
				return err
			}
			if uid != gw && uid != 0 {
				return fmt.Errorf("the peer uid %d is not %s", uid, gateway.User)
			}
			return nil
		},
		Delay: 2 * time.Second,
		Log:   log,
	})
	if err != nil {
		return fail("%v", err)
	}
	return 0
}

// socketListener returns the socket that systemd gives the process.
func socketListener() (net.Listener, error) {
	if os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) || os.Getenv("LISTEN_FDS") != "1" {
		return nil, errors.New("no socket from systemd: start jad-login.socket")
	}
	f := os.NewFile(3, "jad-login.sock")
	defer f.Close()
	return net.FileListener(f)
}

// startUserDaemon starts the user manager of the user, then the jad unit
// of that user. If the user did not run 'jad install', the gateway waits
// for a link in vain and tells the user.
func startUserDaemon(name string, uid int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "systemctl", "start", fmt.Sprintf("user@%d.service", uid)).CombinedOutput(); err != nil {
		return fmt.Errorf("start user@%d.service: %v: %s", uid, err, strings.TrimSpace(string(out)))
	}
	// systemctl connects to the manager of the user through the system
	// bus. As that user, with only XDG_RUNTIME_DIR, it fails with EPERM.
	if out, err := exec.CommandContext(ctx, "systemctl", "--user", "-M", name+"@.host", "start", "jad.service").CombinedOutput(); err != nil {
		return fmt.Errorf("start jad.service of %s: %v: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}
