---
id: F061
title: Chat: jad offers LSP plugins
status: done
phase:
tags: [web, ai, guest]
decisions: [ADR-016]
files: [internal/guest/chatmcp.go, internal/guest/chatmcp_test.go, internal/guest/chat.go, internal/guest/session.go, internal/guest/testdata/chat-spike-mcp.jsonl, internal/proto/proto.go, internal/daemon/api.go, internal/daemon/term.go, web/src/lib/chat.ts, web/src/lib/chatmcp.test.ts, web/src/ChatView.svelte, web/src/PluginOffer.svelte, README.md, CHANGELOG.md]
---

## Goal
The chat offers the LSP plugin of claude-plugins-official for a language of the repo, as the TUI does, and installs it on a click.

## Requirements
- Offer a plugin if it declares lspServers, a file of the repo has one of its extensions, its command is on PATH, and claude plugin list does not list it.
- Install runs claude plugin install NAME@claude-plugins-official, then reloads; only an offered name is taken.
- Not now hides the offer in the view; Never for this repo keeps the name in localStorage.

## Acceptance
The offer takes a plugin of the catalog with lspServers whose extension is in the repo, outside node_modules, whose command is on PATH, and that claude plugin list does not list; Install takes only an offered name, runs claude plugin install, removes the offer and reloads (TestOfferPlugins). Checked against the real catalog of the host: a repo with a .rs file got rust-analyzer-lsp, and the jad repo got none, as gopls is not on PATH. Checked in headless Firefox: Install, Not now and Never for this repo. make test passes.
