---
id: F021
title: Language server bridge
status: planned
phase: P07
tags: [editor, guest, lsp]
decisions: []
files: []
---

## Goal
Diagnostics, hover, completion and go to definition in the editor from a language server that runs in the container.

## Requirements
- The guest starts the server of the language (gopls, typescript-language-server, pyright-langserver, rust-analyzer when installed) without a shell and pipes its stdio to the daemon.
- The page talks LSP JSON-RPC through the daemon; no LSP traffic reaches the host otherwise.
- A minimal client in the page, no vscode API layer.

## Acceptance
