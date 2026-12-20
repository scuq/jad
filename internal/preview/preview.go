// Package preview serves Markdown files as HTML and images of a repo on an
// origin of their own, and Markdown texts that the workbench gives it for a
// while, as the plan of a chat. Content of a repo never renders in the origin of the
// workbench: a page there can call the API with the session of the user.
// Here, a page has no session, runs no script, and reaches no other host.
package preview

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"github.com/scuq/jad/internal/proto"
)

// TTL is the lifetime of a token.
const TTL = time.Hour

// maxTokens caps the tokens in memory. The workbench asks for one token for
// each repo and hour, so the cap stops only a broken client.
const maxTokens = 1000

// DocMax is the limit of a Markdown text that the workbench gives.
const DocMax = 256 << 10

// maxDocs caps the tokens with a text. Older texts go first.
const maxDocs = 16

// ErrBadDoc is the error of a text that the preview does not keep.
var ErrBadDoc = errors.New("preview: bad document")

// Tokens are the capability tokens of the previews. A token names one repo
// and ends after TTL. A restart of the daemon ends all tokens.
type Tokens struct {
	mu  sync.Mutex
	now func() time.Time
	m   map[[32]byte]token // by SHA-256 of the token
}

type token struct {
	repo  string
	until time.Time
	// doc is a Markdown text that the token shows in place of a file of
	// the repo; name is its title. Images of the text come from the repo.
	doc   []byte
	name  string
	isDoc bool
}

// NewTokens returns an empty token store.
func NewTokens() *Tokens { return &Tokens{now: time.Now, m: map[[32]byte]token{}} }

// Issue returns a new token for repo and its end.
func (t *Tokens) Issue(repo string) (string, time.Time) {
	return t.issue(token{repo: repo})
}

// IssueDoc returns a new token that shows the Markdown text md with the
// title name, and its end. The token shows no file of the repo.
func (t *Tokens) IssueDoc(repo, name, md string) (string, time.Time, error) {
	if len(md) > DocMax {
		return "", time.Time{}, fmt.Errorf("%w: a text of at most %d KiB", ErrBadDoc, DocMax>>10)
	}
	if len(name) > 200 {
		return "", time.Time{}, fmt.Errorf("%w: a name of at most 200 bytes", ErrBadDoc)
	}
	tok, until := t.issue(token{repo: repo, doc: []byte(md), name: name, isDoc: true})
	return tok, until, nil
}

func (t *Tokens) issue(v token) (string, time.Time) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	docs := 0
	for k, w := range t.m {
		if !now.Before(w.until) {
			delete(t.m, k)
		} else if w.isDoc {
			docs++
		}
	}
	if len(t.m) >= maxTokens {
		t.dropOldest(false)
	}
	if v.isDoc && docs >= maxDocs {
		t.dropOldest(true)
	}
	v.until = now.Add(TTL)
	t.m[sha256.Sum256([]byte(tok))] = v
	return tok, v.until
}

// dropOldest removes the token that ends first; with docs, of the tokens
// with a text only.
func (t *Tokens) dropOldest(docs bool) {
	var oldest [32]byte
	first := true
	for k, v := range t.m {
		if docs && !v.isDoc {
			continue
		}
		if first || v.until.Before(t.m[oldest].until) {
			oldest, first = k, false
		}
	}
	if !first {
		delete(t.m, oldest)
	}
}

// Repo returns the repo of a token in force.
func (t *Tokens) Repo(tok string) (string, bool) {
	v, ok := t.get(tok)
	return v.repo, ok
}

func (t *Tokens) get(tok string) (token, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.m[sha256.Sum256([]byte(tok))]
	if !ok || !t.now().Before(v.until) {
		return token{}, false
	}
	return v, true
}

// DropRepo ends the tokens of a repo.
func (t *Tokens) DropRepo(repo string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, v := range t.m {
		if v.repo == repo {
			delete(t.m, k)
		}
	}
}

// Files reads the files of a repo through its guest.
type Files interface {
	ReadFile(ctx context.Context, repo, path string) (proto.FsFile, error)
	ReadBytes(ctx context.Context, repo, path string) (proto.FsBytes, error)
}

// Options configure the preview server.
type Options struct {
	Tokens *Tokens
	Files  Files
	Port   int // the listen port of the previews
	UIPort int // the port of the workbench, the only page that can frame a preview
	Log    *slog.Logger
	// Linked is the gateway mode (ADR-019): the gateway checked the Host,
	// and the workbench is on the same host, one port below.
	Linked bool
}

// Images are the file types that the preview serves as images.
var Images = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".avif": "image/avif", ".bmp": "image/bmp", ".ico": "image/x-icon",
	".svg": "image/svg+xml",
}

// Markdown are the file types that the preview renders as HTML.
var Markdown = map[string]bool{".md": true, ".markdown": true}

// Handler returns the handler of the preview origin. A request is
// GET /TOKEN/PATH. Each answer has a CSP with sandbox: the page has an
// opaque origin, runs no script, and loads images and styles only from
// this origin.
func Handler(opt Options) http.Handler {
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	hosts := map[string]bool{
		fmt.Sprintf("127.0.0.1:%d", opt.Port): true,
		fmt.Sprintf("localhost:%d", opt.Port): true,
	}
	md := goldmark.New(goldmark.WithExtensions(extension.GFM))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		h := w.Header()
		ancestors := fmt.Sprintf("https://127.0.0.1:%[1]d https://localhost:%[1]d", opt.UIPort)
		if opt.Linked {
			ancestors = uiOrigin(host)
			if ancestors == "" {
				http.Error(w, "unknown host", http.StatusMisdirectedRequest)
				return
			}
		}
		h.Set("Content-Security-Policy", fmt.Sprintf("sandbox; default-src 'none'; img-src https://%[1]s data:; "+
			"style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; "+
			"frame-ancestors %[2]s", host, ancestors))
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Embedder-Policy", "require-corp")
		// The sandbox gives the page an opaque origin, so its own images
		// are cross-origin requests.
		h.Set("Cross-Origin-Resource-Policy", "cross-origin")
		h.Set("Cache-Control", "no-store")
		if !opt.Linked && !hosts[host] {
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		tok, file, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		v, ok := opt.Tokens.get(tok)
		if !ok {
			http.Error(w, "the preview link ended; open the preview again", http.StatusNotFound)
			return
		}
		repo := v.repo
		ext := strings.ToLower(path.Ext(file))
		switch {
		case v.isDoc && Markdown[ext]:
			var body bytes.Buffer
			if err := md.Convert(v.doc, &body); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			h.Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprintf(w, page, html.EscapeString(v.name), body.Bytes())
		case Markdown[ext]:
			f, err := opt.Files.ReadFile(r.Context(), repo, file)
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			var body bytes.Buffer
			if err := md.Convert([]byte(f.Content), &body); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			h.Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprintf(w, page, html.EscapeString(f.Path), body.Bytes())
		case Images[ext] != "":
			b, err := opt.Files.ReadBytes(r.Context(), repo, file)
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			h.Set("Content-Type", Images[ext])
			_, _ = w.Write(b.Data)
		default:
			http.Error(w, "no preview for this file type", http.StatusNotFound)
		}
	})
}

// uiOrigin returns the origin of the workbench of the gateway for the
// preview host, which has the port of the workbench plus one, or "".
func uiOrigin(host string) string {
	name, port, err := net.SplitHostPort(host)
	p, perr := strconv.Atoi(port)
	if err != nil || perr != nil || p < 2 || p > 65535 {
		return ""
	}
	return "https://" + net.JoinHostPort(name, strconv.Itoa(p-1))
}

// page is the HTML of a Markdown preview, in the colors of the workbench.
const page = `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>%s</title>
<style>
:root { color-scheme: dark; }
body { margin: 0; padding: 16px 24px; background: #1a1a1a; color: #d4d4d4;
  font: 14px/1.6 system-ui, sans-serif; max-width: 860px; }
a { color: #6cb6ff; }
h1, h2, h3, h4 { color: #f0f0f0; line-height: 1.3; }
h1, h2 { border-bottom: 1px solid #333; padding-bottom: 4px; }
code, pre { font-family: ui-monospace, monospace; font-size: 13px; background: #242424; }
code { padding: 1px 4px; border-radius: 3px; }
pre { padding: 8px 12px; overflow-x: auto; border-radius: 4px; }
pre code { padding: 0; }
blockquote { margin: 0; padding-left: 12px; border-left: 3px solid #444; color: #a0a0a0; }
table { border-collapse: collapse; }
th, td { border: 1px solid #333; padding: 4px 8px; }
img { max-width: 100%%; }
</style></head><body>
%s</body></html>
`
