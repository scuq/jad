---
id: F020
title: Markdown and image preview on its own origin
status: done
phase: P07
tags: [web, security, preview]
decisions: []
files: [internal/preview/, internal/proto/proto.go, internal/guest/files.go, internal/guest/guest.go, internal/guest/files_test.go, internal/daemon/files.go, internal/daemon/daemon.go, internal/daemon/api.go, internal/web/server.go, internal/web/server_test.go, cmd/aditor/daemon.go, web/src/lib/preview.ts, web/src/lib/git.test.ts, web/src/Editor.svelte, go.mod, go.sum, README.md]
---

## Goal
Show a Markdown file as HTML and an image of a repo, never in the origin of the workbench.

## Requirements
- A second TLS listener on the port after the UI port serves only previews, with a capability token for each repo and an end time.
- Markdown renders without raw HTML; each answer has a sandbox CSP with no script.
- The guest reads the bytes of an image up to 512 KiB; the editor shows the preview beside the tab.

## Acceptance
A second TLS listener on the UI port + 1 serves only GET /TOKEN/PATH. Tokens are 32 random bytes, kept as SHA-256, one repo each, 1 h, dropped at stop and remove (POST /v1/repos/{id}/preview). Markdown renders with goldmark (GFM, no raw HTML, no javascript: links); images (png, jpeg, gif, webp, avif, bmp, ico, svg) come from the new guest method fs.bytes up to 512 KiB. Each answer has CSP sandbox; default-src 'none'; frame-ancestors of the UI origin; nosniff, no-referrer, COEP require-corp, CORP cross-origin, no-store. The workbench CSP gains frame-src of the preview origin only. Tests: TestPreview (render, no script/onerror/javascript:, CSP, image type, other repo, unknown type and token, host check, TTL, DropRepo), readFile in the guest test, frame-src in the web test, previewKind and encodePath in vitest. Real daemon: :7434 listens; no token 404; wrong Host 421; ../ and a symlink out of /work 404 with the guest refusal. Browser: the Preview button opens a sandbox iframe on :7434 that shows heading, table and the PNG with the script dropped; an image in the tree opens in the preview; no CSP violation in the workbench. make test passes.
