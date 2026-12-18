---
id: F021
title: Language server bridge
status: done
phase: P07
tags: [editor, guest, lsp]
decisions: []
files: [internal/guest/lsp.go, internal/guest/lsp_test.go, internal/guest/reap.go, internal/guest/git.go, internal/guest/search.go, internal/guest/guest.go, internal/proto/proto.go, internal/daemon/lsp.go, internal/daemon/daemon.go, internal/daemon/daemon_test.go, internal/web/lsp.go, internal/web/server.go, web/src/lib/lsp.ts, web/src/lib/lsp.test.ts, web/src/lib/monaco.ts, web/src/Editor.svelte, assets/Containerfile, README.md]
---

## Goal
Diagnostics, hover, completion and go to definition in the editor from a language server that runs in the container.

## Requirements
- The guest starts the server of the language (gopls, typescript-language-server, pyright-langserver, rust-analyzer when installed) without a shell and pipes its stdio to the daemon.
- The page talks LSP JSON-RPC through the daemon; no LSP traffic reaches the host otherwise.
- A minimal client in the page, no vscode API layer.

## Acceptance
The guest starts gopls, typescript-language-server, pyright-langserver, rust-analyzer or clangd with no shell in /work (lsp.start/send/stop), frames stdio with Content-Length, drops messages over 512 KiB or not JSON, and stops all servers when the daemon connection ends. The daemon relays each server on /ws/lsp (one WebSocket each, buffer 1024, overflow ends the server), drops them on detach and on guest disconnect, and records lsp.start. The page has a minimal JSON-RPC client: initialize, didOpen/didChange (full text, flushed before each request)/didSave/didClose, publishDiagnostics to markers, hover (Markdown, not trusted), completion, definition through registerEditorOpener into openAt; workspace/applyEdit is refused. Also fixed: git and rg ran without ownPids, so pid 1's reaper could take their exit status; startOwn/waitOwn now guard them. The Containerfile installs typescript, typescript-language-server and pyright. Tests: TestReadLsp, TestLspUnknownAndMissing, TestLspEcho (real process), TestLanguageServerRelay (daemon with a fake gopls), vitest lsp helpers. Real container with gopls: hover on Needle shows func Needle() int, F12 opens needle.go at line 4, a type error gives a squiggle, Ctrl-Space lists Needle; after the page closes no gopls runs; no CSP violation. make test passes.
