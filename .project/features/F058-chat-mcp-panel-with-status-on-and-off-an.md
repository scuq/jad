---
id: F058
title: Chat: MCP panel with status, on and off, and OAuth
status: done
phase:
tags: [web, ai, guest]
decisions: [ADR-016]
files: [internal/guest/chatmcp.go, internal/guest/chatmcp_test.go, internal/guest/chat.go, internal/guest/session.go, internal/guest/testdata/chat-spike-mcp.jsonl, internal/proto/proto.go, internal/daemon/api.go, internal/daemon/term.go, web/src/lib/chat.ts, web/src/lib/chatmcp.test.ts, web/src/ChatView.svelte, web/src/McpPanel.svelte, README.md, docs/spikes.md, docs/threat-model.md, CHANGELOG.md]
---

## Goal
The chat lists its MCP servers with their state, turns a server off and on, reconnects it, and signs in to a server with OAuth, as /mcp does in the TUI.

## Requirements
- Ops mcp_status, mcp_toggle, mcp_reconnect, mcp_auth and mcp_callback; the guest checks each server name against the last list of claude.
- The list keeps the host of a remote server, never its URL.
- OAuth: the guest passes an https authUrl only; it takes a redirect only to localhost with the callback port of the open sign-in.
- Web: the MCP button in the chat header, amber for a sign-in or approval, red for a failed server; the list asks again while a server starts.

## Acceptance
The chat lists its MCP servers with state, scope, transport, target and tools from mcp_status, and keeps no URL of a remote server (TestMCPRowsFromFixture). Turn off, Turn on, Reconnect and Status send the control requests for a known name only, and an error of claude shows as a note (TestMCPToggleAndErrors). Sign in passes the https authUrl; the guest takes only a redirect to localhost with the callback port of that sign-in (TestMCPAuthAndCallback). The header button shows connected of all, amber for a sign-in or approval, red for a failed server (chatmcp.test.ts). Checked against Claude Code 2.1.353 and in headless Firefox, wide and narrow. make test, biome, svelte-check and vitest pass.
