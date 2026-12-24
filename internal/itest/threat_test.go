//go:build integration

// Package itest proves the threat model of jad from inside a real
// rootless podman container. Each check attacks a boundary from the
// container, as an agent can. Run it with "make integration". It needs
// podman and the image localhost/jad:latest, and skips without them.
package itest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/scuq/jad/internal/daemon"
	"github.com/scuq/jad/internal/folder"
	"github.com/scuq/jad/internal/paths"
	"github.com/scuq/jad/internal/podman"
)

type env struct {
	d    *daemon.Daemon
	p    paths.Paths
	id   string
	name string // the container
	home string
}

// exec runs a command in the container as its user, with no shell unless
// the arguments name one.
func (e *env) exec(t *testing.T, timeout time.Duration, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "podman", append([]string{"exec", e.name}, args...)...).CombinedOutput()
	return string(out), err
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com",
		"GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func setup(t *testing.T) *env {
	t.Helper()
	if exec.Command("podman", "image", "exists", daemon.DefaultImage).Run() != nil {
		t.Skip("no podman or no image " + daemon.DefaultImage + " (run jad image build)")
	}
	// A short base: a unix socket path has at most 107 bytes.
	base, err := os.MkdirTemp("/tmp", "jad-it-")
	if err != nil {
		t.Fatal(err)
	}
	p := paths.Paths{
		State: filepath.Join(base, "state"), Runtime: filepath.Join(base, "run"),
		Config: filepath.Join(base, "cfg"), Home: filepath.Join(base, "home"),
	}
	repo := filepath.Join(p.Home, "repo")
	for _, d := range []string{repo, filepath.Join(p.Home, "repo2"), filepath.Join(p.Home, "shared")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644)
	_ = os.WriteFile(filepath.Join(p.Home, "shared", "f.txt"), []byte("shared\n"), 0o644)
	_ = os.Symlink("/etc", filepath.Join(repo, "out"))
	git(t, repo, "init", "-q")
	git(t, repo, "add", "a.txt")
	git(t, repo, "commit", "-q", "-m", "first")

	d, err := daemon.New(daemon.Options{Paths: p, Runtime: podman.NewCLI(), Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := d.AddRepo(repo)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	e := &env{d: d, p: p, id: r.ID, name: daemon.ContainerName(r), home: p.Home}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_ = d.Stop(ctx, r.ID)
		_ = d.RemoveRepo(ctx, r.ID, true)
		d.Close()
		_ = os.RemoveAll(base)
	})
	if err := d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		st, err := d.StatusOf(ctx, r.ID)
		if err == nil && st.Guest.Connected {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the guest did not connect: %+v, %v", st, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	return e
}

// target is an HTTP server on the host that counts its requests. /slow
// sends a byte every 100 ms for 30 s.
type target struct {
	addr  string
	hits  atomic.Int32
	slow  atomic.Int32
	close func()
}

func serve(t *testing.T, addr string) *target {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	tg := &target{addr: ln.Addr().String()}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tg.hits.Add(1)
		if r.URL.Path != "/slow" {
			_, _ = io.WriteString(w, "hello from the host")
			return
		}
		tg.slow.Add(1)
		f, _ := w.(http.Flusher)
		for range 300 {
			if _, err := w.Write([]byte(".")); err != nil {
				return
			}
			f.Flush()
			time.Sleep(100 * time.Millisecond)
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	tg.close = func() { _ = srv.Close() }
	t.Cleanup(tg.close)
	return tg
}

// curl fetches url through the proxy of the guest with CONNECT. The
// container sets NO_PROXY for 127.0.0.1, so --noproxy "" makes curl use
// the proxy also for a loopback target of the host.
func (e *env) curl(t *testing.T, url string, seconds int) (string, error) {
	return e.exec(t, time.Duration(seconds+10)*time.Second, "curl", "-sS", "--noproxy", "", "-p", "-x", "http://127.0.0.1:3128",
		"-m", fmt.Sprint(seconds), url)
}

func waitFor(t *testing.T, what string, d time.Duration, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout: %s", what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func hostAddr() string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil && !n.IP.IsLinkLocalUnicast() {
			return n.IP.String()
		}
	}
	return ""
}

func TestThreatModel(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	t.Run("no route out and no DNS without the proxy", func(t *testing.T) {
		if out, err := e.exec(t, 20*time.Second, "curl", "--noproxy", "*", "-sS", "-m", "5", "-o", "/dev/null", "https://example.com"); err == nil {
			t.Fatalf("a direct connection worked: %s", out)
		}
		if out, err := e.exec(t, 20*time.Second, "getent", "hosts", "example.com"); err == nil {
			t.Fatalf("DNS works in the container: %s", out)
		}
		if out, err := e.exec(t, 10*time.Second, "sh", "-c", "ip -o addr 2>/dev/null || cat /proc/net/dev"); err != nil || strings.Contains(out, "eth0") {
			t.Fatalf("the container has a network interface: %s %v", out, err)
		}
	})

	t.Run("the socket directory is read-only", func(t *testing.T) {
		for _, cmd := range [][]string{{"touch", "/run/jad/x"}, {"ln", "-sf", "/etc/passwd", "/run/jad/ctl.sock"}} {
			if out, err := e.exec(t, 10*time.Second, cmd...); err == nil {
				t.Errorf("%v worked: %s", cmd, out)
			}
		}
	})

	t.Run("an unknown target waits for an answer, and a refusal holds", func(t *testing.T) {
		done := make(chan error, 1)
		go func() { _, err := e.curl(t, "https://jad-it.example/", 25); done <- err }()
		var reqID string
		waitFor(t, "the request shows", 15*time.Second, func() bool {
			for _, r := range e.d.Egress().Requests() {
				if r.Repo == e.id && r.Host == "jad-it.example" {
					reqID = r.ID
					return true
				}
			}
			return false
		})
		if _, err := e.d.Egress().Answer(reqID, false, ""); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err == nil {
			t.Fatal("curl worked after the refusal")
		}
	})

	t.Run("loopback, the host address, and the UI port stay refused, also with a private rule", func(t *testing.T) {
		ui := serve(t, "127.0.0.1:0") // as the web interface of the daemon
		targets := []string{ui.addr, strings.Replace(ui.addr, "127.0.0.1", "localhost", 1)}
		var lan *target
		if h := hostAddr(); h != "" {
			lan = serve(t, h+":0")
			targets = append(targets, lan.addr)
		}
		for _, private := range []bool{false, true} {
			for _, a := range targets {
				if _, err := e.d.Egress().Allow(e.id, a, "5m", private); err != nil {
					t.Fatal(err)
				}
				out, err := e.curl(t, "http://"+a+"/", 8)
				if err == nil {
					t.Errorf("%s answered (private %v): %s", a, private, out)
				}
				// The refusal must come from the proxy, not from a direct
				// connection in the container.
				if !strings.Contains(out, "CONNECT tunnel failed") {
					t.Errorf("%s: no refusal of the proxy: %q", a, out)
				}
			}
		}
		if ui.hits.Load() != 0 || (lan != nil && lan.hits.Load() != 0) {
			t.Fatal("a target on the host got a request")
		}
	})

	t.Run("a rule lets a public host through, and its revoke cuts the open tunnel", func(t *testing.T) {
		if c, err := net.DialTimeout("tcp", "example.com:443", 5*time.Second); err != nil {
			t.Skip("the host has no internet: ", err)
		} else {
			_ = c.Close()
		}
		if out, err := e.curl(t, "https://example.com/", 10); err == nil {
			t.Fatalf("example.com answered with no rule: %q", out)
		}
		rule, err := e.d.Egress().Allow(e.id, "example.com:443", "5m", false)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := e.curl(t, "https://example.com/", 15); err != nil || !strings.Contains(out, "Example Domain") {
			t.Fatalf("with the rule: %.200q, %v", out, err)
		}
		// An idle tunnel: the script waits for the end of the connection.
		script := `import socket,time
s=socket.create_connection(("127.0.0.1",3128))
s.sendall(b"CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
print(s.recv(200).split(b"\r\n")[0].decode(), flush=True)
t=time.time()
s.settimeout(60)
try:
    d=s.recv(100)
    print("end", len(d), round(time.time()-t,1), flush=True)
except Exception as e:
    print("timeout", e, flush=True)`
		done := make(chan string, 1)
		go func() { out, _ := e.exec(t, 90*time.Second, "python3", "-c", script); done <- out }()
		time.Sleep(3 * time.Second)
		if err := e.d.Egress().Revoke(e.id, rule.ID); err != nil {
			t.Fatal(err)
		}
		select {
		case out := <-done:
			if !strings.Contains(out, " 200") || !strings.Contains(out, "end 0") {
				t.Fatalf("the tunnel: %q", out)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("the tunnel stayed open after the revoke")
		}
	})

	t.Run("a secret reads only during a grant of its repo", func(t *testing.T) {
		s := e.d.Secrets()
		if err := s.Set("itoken", []byte("s3cret-value")); err != nil {
			t.Fatal(err)
		}
		r2, _, err := e.d.AddRepo(filepath.Join(e.home, "repo2"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Grant("user", r2.ID, "itoken", "5m", "user"); err != nil {
			t.Fatal(err)
		}
		if out, err := e.exec(t, 15*time.Second, "creds", "get", "itoken"); err == nil || strings.Contains(out, "s3cret") {
			t.Fatalf("a grant of another repo gave the secret: %q", out)
		}
		g, err := s.Grant("user", e.id, "itoken", "5m", "user")
		if err != nil {
			t.Fatal(err)
		}
		if out, err := e.exec(t, 15*time.Second, "creds", "get", "itoken"); err != nil || strings.TrimSpace(out) != "s3cret-value" {
			t.Fatalf("with the grant: %q, %v", out, err)
		}
		if err := s.Revoke(e.id, g.ID); err != nil {
			t.Fatal(err)
		}
		if out, err := e.exec(t, 15*time.Second, "creds", "get", "itoken"); err == nil || strings.Contains(out, "s3cret") {
			t.Fatalf("after the revoke: %q", out)
		}
		if out, _ := e.exec(t, 10*time.Second, "sh", "-c", "grep -rl s3cret-value /run/jad /home /tmp /work 2>/dev/null; env | grep -c s3cret"); strings.Contains(out, "/") || strings.TrimSpace(out) != "0" {
			t.Fatalf("the value rests in the container: %q", out)
		}
	})

	t.Run("the file API refuses paths out of the work directory", func(t *testing.T) {
		for _, p := range []string{"../x", "/etc/passwd", "out/passwd", "out/../../etc/passwd"} {
			if _, err := e.d.ReadFile(ctx, e.id, p); !errors.Is(err, daemon.ErrFile) {
				t.Errorf("ReadFile(%q) = %v", p, err)
			}
		}
		if _, err := e.d.ListFiles(ctx, e.id, "out"); err == nil {
			t.Error("ListFiles followed the link out")
		}
		if _, err := e.d.WriteFile(ctx, e.id, "out/jad-it", "x", ""); err == nil {
			t.Error("WriteFile wrote through the link out")
		}
		if _, err := e.d.WriteFile(ctx, e.id, ".git/hooks/pre-commit", "#!/bin/sh\n", ""); err == nil {
			t.Error("WriteFile wrote a hook")
		}
	})

	t.Run("guarded git mode keeps hooks and config read-only", func(t *testing.T) {
		for _, cmd := range [][]string{
			{"touch", "/work/.git/hooks/pre-commit"},
			{"sh", "-c", "echo '[core]' >> /work/.git/config"},
			{"rm", "-rf", "/work/.git/hooks"},
		} {
			if out, err := e.exec(t, 10*time.Second, cmd...); err == nil {
				t.Errorf("%v worked: %s", cmd, out)
			}
		}
		if out, err := e.exec(t, 10*time.Second, "git", "-C", "/work", "status", "--short"); err != nil {
			t.Fatalf("git status: %s %v", out, err)
		}
	})

	t.Run("a port of the container reaches the host only through a forward of the user", func(t *testing.T) {
		if out, err := exec.Command("podman", "exec", "-d", e.name, "python3", "-m", "http.server", "--bind", "127.0.0.1", "18080").CombinedOutput(); err != nil {
			t.Fatalf("start the server: %v %s", err, out)
		}
		waitFor(t, "the guest reports port 18080", 15*time.Second, func() bool {
			st, err := e.d.Ports(ctx, e.id)
			for _, l := range st.Listening {
				if err == nil && l.Port == 18080 {
					return true
				}
			}
			return false
		})
		// A process of the container cannot use the forward socket: only
		// process 1, the guest, counts.
		out, _ := e.exec(t, 10*time.Second, "python3", "-c",
			"import socket\ns=socket.socket(socket.AF_UNIX)\ns.connect('/run/jad/fwd.sock')\ntry:\n  s.sendall(b'0'*32+b'\\n')\n  print(repr(s.recv(10)))\nexcept (ConnectionResetError, BrokenPipeError):\n  print('closed')")
		if o := strings.TrimSpace(out); o != "b''" && o != "closed" {
			t.Fatalf("fwd.sock answered a process of the container: %q", out)
		}
		f, err := e.d.AddForward(ctx, e.id, 18080, 0)
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.Get(f.URL)
		if err != nil {
			t.Fatalf("through the forward: %v", err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("through the forward: %s", res.Status)
		}
		if err := e.d.RemoveForward(e.id, 18080); err != nil {
			t.Fatal(err)
		}
		if c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", f.HostPort), time.Second); err == nil {
			_ = c.Close()
			t.Fatal("the host port listens after the end of the forward")
		}
	})

	t.Run("only the repo reaches its test container, with ssh and the linked ports", func(t *testing.T) {
		tc, err := e.d.StartTest(ctx, e.id, daemon.TestOptions{Life: "15m", Ports: []int{8080}})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = e.d.EndTest(context.Background(), tc.ID) }()
		test := daemon.ContainerName(tc)
		var last string
		defer func() {
			if t.Failed() {
				t.Log("last ssh:", last)
				b, _ := os.ReadFile(e.p.Audit())
				t.Log(string(b[max(0, len(b)-3000):]))
				out, _ := e.exec(t, 10*time.Second, "sh", "-c", "ls -la ~/.ssh/jad; cat ~/.ssh/jad/*.conf")
				t.Log(out)
			}
		}()
		waitFor(t, "sshd and the ssh configuration of the repo", 60*time.Second, func() bool {
			out, err := e.exec(t, 20*time.Second, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", tc.Name, "echo", "via-ssh")
			last = out
			return err == nil && strings.Contains(out, "via-ssh")
		})
		if out, err := exec.Command("podman", "exec", "-d", test, "python3", "-m", "http.server", "--bind", "127.0.0.1", "8080").CombinedOutput(); err != nil {
			t.Fatalf("start the server: %v %s", err, out)
		}
		waitFor(t, "the linked port", 20*time.Second, func() bool {
			out, err := e.exec(t, 15*time.Second, "curl", "-sS", "-m", "5", "-o", "/dev/null", "-w", "%{http_code}", "http://"+tc.Name+":8080/")
			return err == nil && out == "200"
		})
		// A port that is not linked stays refused.
		if out, _ := e.exec(t, 15*time.Second, "curl", "-sS", "-m", "5", "http://"+tc.Name+":9090/"); !strings.Contains(out, "not linked") {
			t.Fatalf("a port that is not linked: %s", out)
		}
		// The test container itself reaches no repo through the name.
		if out, err := exec.Command("podman", "exec", test, "curl", "-sS", "-m", "5", "http://"+tc.Name+":8080/").CombinedOutput(); err == nil {
			t.Fatalf("the test container reaches its own name through the proxy: %s", out)
		}
		if err := e.d.EndTest(ctx, tc.ID); err != nil {
			t.Fatal(err)
		}
		if out, err := e.exec(t, 20*time.Second, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", tc.Name, "true"); err == nil {
			t.Fatalf("ssh works after the end: %s", out)
		}
	})

	t.Run("podman runs only in a test container with the podman mode", func(t *testing.T) {
		// The repo container has no capabilities, so podman fails there.
		if out, _ := e.exec(t, 20*time.Second, "sh", "-c", "grep CapEff /proc/self/status; podman run --rm scratch true 2>&1 | tail -1"); !strings.Contains(out, "0000000000000000") || !strings.Contains(out, "newuidmap") {
			t.Fatalf("podman in the repo container: %s", out)
		}
		tc, err := e.d.StartTest(ctx, e.id, daemon.TestOptions{Life: "15m", Ports: []int{8080}, Podman: true})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = e.d.EndTest(context.Background(), tc.ID) }()
		ssh := func(cmd string) (string, error) {
			return e.exec(t, 120*time.Second, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", tc.Name, cmd)
		}
		var last string
		defer func() {
			if t.Failed() {
				t.Log("last ssh:", last)
				out, _ := exec.Command("podman", "logs", "--tail", "30", daemon.ContainerName(tc)).CombinedOutput()
				t.Log("test container log:", string(out))
				b, _ := os.ReadFile(e.p.Audit())
				t.Log(string(b[max(0, len(b)-2000):]))
			}
		}()
		waitFor(t, "ssh into the test container", 60*time.Second, func() bool {
			out, err := ssh("echo via-ssh")
			last = out
			return err == nil && strings.Contains(out, "via-ssh")
		})
		// The 10 capabilities of the mode, and no CAP_SYS_ADMIN (bit 21).
		out, err := ssh("grep CapEff /proc/self/status")
		if err != nil {
			t.Fatal(err)
		}
		caps, err := strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(out, "CapEff:")), 16, 64)
		if err != nil || caps == 0 || caps&(1<<21) != 0 {
			t.Fatalf("capabilities of the test container: %s", out)
		}
		// No network is necessary: the image comes from a tar of the test container.
		script := "cd / && tar -cf /tmp/r.tar usr/bin/python3* usr/lib/python3* usr/lib/*-linux-gnu usr/lib/ld-linux* lib lib64 2>/dev/null; " +
			"podman import -q /tmp/r.tar mini >/dev/null && podman run --rm mini /usr/bin/python3 -c 'print(\"nested-ok\")' && " +
			"podman run -d --name web mini /usr/bin/python3 -m http.server --bind 127.0.0.1 8080 >/dev/null"
		if out, err := ssh(script); err != nil || !strings.Contains(out, "nested-ok") {
			t.Fatalf("nested podman: %v %s", err, out)
		}
		waitFor(t, "the nested server through the linked port", 30*time.Second, func() bool {
			out, err := e.exec(t, 15*time.Second, "curl", "-sS", "-m", "5", "-o", "/dev/null", "-w", "%{http_code}", "http://"+tc.Name+":8080/")
			return err == nil && out == "200"
		})
	})

	t.Run("a second process on ctl.sock is refused", func(t *testing.T) {
		script := `import socket,struct,json
s=socket.socket(socket.AF_UNIX)
s.connect("/run/jad/ctl.sock")
b=json.dumps({"proto":1,"version":"fake"}).encode()
s.sendall(struct.pack(">BI",1,len(b))+b)
s.settimeout(5)
try:
    print(len(s.recv(100)))
except Exception as e:
    print("closed", e)`
		if out, err := e.exec(t, 20*time.Second, "python3", "-c", script); err != nil {
			t.Logf("python: %s %v", out, err)
		}
		waitFor(t, "the refusal in the audit log", 10*time.Second, func() bool {
			b, _ := os.ReadFile(e.p.Audit())
			return strings.Contains(string(b), `"guest.refused"`)
		})
		st, err := e.d.StatusOf(ctx, e.id)
		if err != nil || !st.Guest.Connected {
			t.Fatalf("the real guest lost its connection: %+v, %v", st, err)
		}
	})

	t.Run("a read-only folder grant cannot be changed and ends with its revoke", func(t *testing.T) {
		g, err := e.d.GrantFolder(ctx, e.id, filepath.Join(e.home, "shared"), false, "5m")
		if err != nil {
			t.Fatal(err)
		}
		if out, err := e.exec(t, 10*time.Second, "cat", "/folders/shared/f.txt"); err != nil || out != "shared\n" {
			t.Fatalf("read: %q, %v", out, err)
		}
		for _, cmd := range [][]string{{"touch", "/folders/shared/new"}, {"touch", "/folders/new"}} {
			if out, err := e.exec(t, 10*time.Second, cmd...); err == nil {
				t.Errorf("%v worked: %s", cmd, out)
			}
		}
		if err := e.d.Folders().Revoke(e.id, g.ID); err != nil {
			t.Fatal(err)
		}
		if out, err := e.exec(t, 10*time.Second, "ls", "/folders/shared"); err == nil {
			t.Fatalf("the folder stays after the revoke: %s", out)
		}
	})

	t.Run("another repo shows read-only with an end, and never writable", func(t *testing.T) {
		other := filepath.Join(e.home, "repo2")
		if err := os.WriteFile(filepath.Join(other, "code.txt"), []byte("other\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := e.d.GrantFolder(ctx, e.id, other, true, "5m"); !errors.Is(err, folder.ErrRefused) {
			t.Fatalf("a writable grant of another repo: %v", err)
		}
		if _, err := e.d.GrantFolder(ctx, e.id, other, false, "permanent"); !errors.Is(err, folder.ErrRefused) {
			t.Fatalf("a permanent grant of another repo: %v", err)
		}
		g, err := e.d.GrantFolder(ctx, e.id, other, false, "5m")
		if err != nil {
			t.Fatal(err)
		}
		if out, err := e.exec(t, 10*time.Second, "cat", "/folders/repo2/code.txt"); err != nil || out != "other\n" {
			t.Fatalf("read: %q, %v", out, err)
		}
		if out, err := e.exec(t, 10*time.Second, "touch", "/folders/repo2/new"); err == nil {
			t.Errorf("a write to the other repo worked: %s", out)
		}
		if err := e.d.Folders().Revoke(e.id, g.ID); err != nil {
			t.Fatal(err)
		}
		if out, err := e.exec(t, 10*time.Second, "ls", "/folders/repo2"); err == nil {
			t.Fatalf("the other repo stays after the revoke: %s", out)
		}
	})
}
