package daemon

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/scuq/jad/internal/guest"
)

// A forward gives a port of the guest on 127.0.0.1 of the host, and to the
// gateway through ForwardHandler, until RemoveForward.
func TestPortForward(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	dir := e.p.Instance(r.ID)
	g := guest.New(guest.Config{CtlSocket: filepath.Join(dir, "ctl.sock"), FwdSocket: filepath.Join(dir, "fwd.sock")})
	go func() { _ = g.Run() }()
	waitFor(t, "guest connects", func() bool { return e.connected(t, r.ID) })

	dev := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/go" {
			http.Redirect(w, r, "http://localhost:"+r.Host[strings.LastIndex(r.Host, ":")+1:]+"/there", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, "dev "+r.Host+" "+r.Header.Get("Cookie"))
	}))
	defer dev.Close()
	port := dev.Listener.Addr().(*net.TCPAddr).Port

	if _, err := e.d.DialForward(ctx, r.ID, port); !errors.Is(err, ErrNoForward) {
		t.Fatalf("a dial without a forward: %v", err)
	}
	// The test server holds the port on the host, so the forward takes a
	// free port.
	f, err := e.d.AddForward(ctx, r.ID, port, 0)
	if err != nil || f.Port != port || f.HostPort == port || f.URL != "http://127.0.0.1:"+strconv.Itoa(f.HostPort)+"/" {
		t.Fatalf("AddForward = %+v, %v", f, err)
	}
	res, err := http.Get(f.URL)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if !strings.HasPrefix(string(b), "dev 127.0.0.1:"+strconv.Itoa(f.HostPort)) {
		t.Fatalf("through the host port: %q", b)
	}
	st, err := e.d.Ports(ctx, r.ID)
	if err != nil || len(st.Forwards) != 1 || st.Forwards[0].HostPort != f.HostPort {
		t.Fatalf("Ports = %+v, %v", st, err)
	}

	h := e.d.ForwardHandler()
	req := httptest.NewRequest("GET", "/x", nil)
	req.Header.Set(ForwardHeader, r.ID+"."+strconv.Itoa(port))
	req.Header.Set("Cookie", "app=1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "dev localhost:"+strconv.Itoa(port)+" app=1" {
		t.Fatalf("through the gateway handler: %d %q", rec.Code, rec.Body)
	}
	req = httptest.NewRequest("GET", "/go", nil)
	req.Header.Set(ForwardHeader, r.ID+"."+strconv.Itoa(port))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if loc := rec.Header().Get("Location"); rec.Code != http.StatusFound || loc != "/there" {
		t.Fatalf("redirect: %d %q", rec.Code, loc)
	}
	req = httptest.NewRequest("GET", "/x", nil)
	req.Header.Set(ForwardHeader, r.ID+".1")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "no forward") {
		t.Fatalf("a port without a forward: %d %q", rec.Code, rec.Body)
	}

	if err := e.d.RemoveForward(r.ID, port); err != nil {
		t.Fatal(err)
	}
	if _, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(f.HostPort)); err == nil {
		t.Fatal("the host port listens after RemoveForward")
	}
	if code, _ := e.call(t, "DELETE", "/v1/repos/"+r.ID+"/ports/"+strconv.Itoa(port), ""); code != http.StatusNotFound {
		t.Fatalf("remove twice: %d", code)
	}
	if code, body := e.call(t, "POST", "/v1/repos/"+r.ID+"/ports", `{"port":70000}`); code != http.StatusBadRequest {
		t.Fatalf("a bad port: %d %s", code, body)
	}
	if code, body := e.call(t, "POST", "/v1/repos/"+r.ID+"/ports", `{"port":`+strconv.Itoa(port)+`}`); code != http.StatusCreated {
		t.Fatalf("add through the API: %d %s", code, body)
	}
	if err := e.d.Stop(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.d.Ports(ctx, r.ID); len(st.Forwards) != 0 {
		t.Fatalf("a forward after Stop: %+v", st)
	}
}

func TestLocalPath(t *testing.T) {
	for in, want := range map[string]string{
		"http://localhost:5173/a?b": "/a?b",
		"http://127.0.0.1:5173":     "/",
		"http://localhost:51730/a":  "http://localhost:51730/a",
		"https://example.com/":      "https://example.com/",
		"/rel":                      "/rel",
	} {
		if got := localPath(in, 5173); got != want {
			t.Errorf("localPath(%q) = %q, want %q", in, got, want)
		}
	}
}
