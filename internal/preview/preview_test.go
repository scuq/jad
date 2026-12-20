package preview

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/scuq/jad/internal/proto"
)

type files map[string]string // "repo/path" -> content

func (f files) ReadFile(_ context.Context, repo, p string) (proto.FsFile, error) {
	c, ok := f[repo+"/"+p]
	if !ok {
		return proto.FsFile{}, errors.New("no such file")
	}
	return proto.FsFile{Path: p, Content: c}, nil
}

func (f files) ReadBytes(_ context.Context, repo, p string) (proto.FsBytes, error) {
	c, ok := f[repo+"/"+p]
	if !ok {
		return proto.FsBytes{}, errors.New("no such file")
	}
	return proto.FsBytes{Path: p, Data: []byte(c)}, nil
}

func get(t *testing.T, h http.Handler, host, url string) (*http.Response, string) {
	t.Helper()
	req := httptest.NewRequest("GET", url, nil)
	req.Host = host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	res := rec.Result()
	body, _ := io.ReadAll(res.Body)
	return res, string(body)
}

func TestPreview(t *testing.T) {
	tokens := NewTokens()
	fs := files{
		"r1/docs/a.md":    "# Title\n\n<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>\n\n[x](javascript:alert(1)) ![i](img.png)\n",
		"r1/docs/img.png": "\x89PNG",
		"r1/main.go":      "package main",
		"r2/b.md":         "secret of r2",
	}
	h := Handler(Options{Tokens: tokens, Files: fs, Port: 7434, UIPort: 7433})
	tok, until := tokens.Issue("r1")
	if time.Until(until) < 59*time.Minute {
		t.Fatalf("until = %v", until)
	}

	res, body := get(t, h, "127.0.0.1:7434", "/"+tok+"/docs/a.md")
	csp := res.Header.Get("Content-Security-Policy")
	if res.StatusCode != 200 || !strings.HasPrefix(csp, "sandbox;") || !strings.Contains(csp, "default-src 'none'") ||
		!strings.Contains(csp, "frame-ancestors https://127.0.0.1:7433 ") {
		t.Fatalf("status %d, CSP %q", res.StatusCode, csp)
	}
	if !strings.Contains(body, "<h1>Title</h1>") || !strings.Contains(body, `src="img.png"`) {
		t.Fatalf("no render: %s", body)
	}
	for _, bad := range []string{"<script", "onerror", "javascript:"} {
		if strings.Contains(body, bad) {
			t.Errorf("the page has %q: %s", bad, body)
		}
	}
	if res, body := get(t, h, "127.0.0.1:7434", "/"+tok+"/docs/img.png"); res.Header.Get("Content-Type") != "image/png" || body != "\x89PNG" {
		t.Fatalf("image: %v %q", res.Header, body)
	}
	for url, want := range map[string]int{
		"/" + tok + "/main.go":                       404, // no preview type
		"/" + tok + "/b.md":                          404, // a file of another repo
		"/" + tok + "/none.md":                       404,
		"/" + strings.Repeat("0", 64) + "/docs/a.md": 404, // unknown token
		"/docs/a.md":                                 404,
	} {
		if res, _ := get(t, h, "127.0.0.1:7434", url); res.StatusCode != want {
			t.Errorf("%s: %d, want %d", url, res.StatusCode, want)
		}
	}
	if res, _ := get(t, h, "127.0.0.1:7433", "/"+tok+"/docs/a.md"); res.StatusCode != http.StatusMisdirectedRequest {
		t.Errorf("the host of the workbench: %d", res.StatusCode)
	}
	if res, _ := get(t, h, "evil.example:7434", "/"+tok+"/docs/a.md"); res.StatusCode != http.StatusMisdirectedRequest {
		t.Errorf("another host: %d", res.StatusCode)
	}

	// The token ends after TTL and with DropRepo.
	tokens.now = func() time.Time { return time.Now().Add(TTL + time.Second) }
	if _, ok := tokens.Repo(tok); ok {
		t.Error("the token outlived its TTL")
	}
	tokens.now = time.Now
	tok2, _ := tokens.Issue("r1")
	tokens.DropRepo("r1")
	if _, ok := tokens.Repo(tok2); ok {
		t.Error("DropRepo kept the token")
	}
}

func TestPreviewDoc(t *testing.T) {
	tokens := NewTokens()
	fs := files{"r1/img.png": "\x89PNG", "r1/a.md": "# File"}
	h := Handler(Options{Tokens: tokens, Files: fs, Port: 7434, UIPort: 7433})
	tok, _, err := tokens.IssueDoc("r1", "Plan <1>", "# Plan\n\n<script>alert(1)</script>\n\n![i](img.png)\n")
	if err != nil {
		t.Fatal(err)
	}
	res, body := get(t, h, "127.0.0.1:7434", "/"+tok+"/plan.md")
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Security-Policy"), "sandbox;") {
		t.Fatalf("status %d, CSP %q", res.StatusCode, res.Header.Get("Content-Security-Policy"))
	}
	if !strings.Contains(body, "<h1>Plan</h1>") || !strings.Contains(body, "<title>Plan &lt;1&gt;</title>") || strings.Contains(body, "<script") {
		t.Fatalf("render: %s", body)
	}
	// A Markdown path shows the text, never the file; images come from the repo.
	if _, body := get(t, h, "127.0.0.1:7434", "/"+tok+"/a.md"); strings.Contains(body, "File") {
		t.Fatalf("the doc token showed a file: %s", body)
	}
	if _, body := get(t, h, "127.0.0.1:7434", "/"+tok+"/img.png"); body != "\x89PNG" {
		t.Fatalf("image: %q", body)
	}

	if _, _, err := tokens.IssueDoc("r1", "big", strings.Repeat("x", DocMax+1)); !errors.Is(err, ErrBadDoc) {
		t.Fatalf("a text over DocMax: %v", err)
	}
	// The tokens with a text are capped; the oldest goes first.
	file, _ := tokens.Issue("r1")
	for range maxDocs {
		if _, _, err := tokens.IssueDoc("r1", "p", "x"); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := tokens.Repo(tok); ok {
		t.Error("the oldest text stayed past maxDocs")
	}
	if _, ok := tokens.Repo(file); !ok {
		t.Error("a text pushed out a file token")
	}
}

func TestLinkedPermitsTheGatewayHost(t *testing.T) {
	tk := NewTokens()
	tok, _ := tk.Issue("r1")
	h := Handler(Options{Tokens: tk, Files: files{"r1/README.md": "# hi"}, Linked: true})
	res, body := get(t, h, "host.example:7434", "/"+tok+"/README.md")
	if res.StatusCode != http.StatusOK || !strings.Contains(body, "<h1>hi</h1>") {
		t.Fatalf("status %d body %q", res.StatusCode, body)
	}
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors https://host.example:7433") {
		t.Errorf("CSP %q", csp)
	}
	if res, _ := get(t, h, "host.example", "/"+tok+"/README.md"); res.StatusCode != http.StatusMisdirectedRequest {
		t.Errorf("a host with no port: status %d", res.StatusCode)
	}
}
