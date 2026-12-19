---
id: F060
title: Chat: add MCP servers and approve servers of .mcp.json
status: done
phase:
tags: [web, ai, guest, security]
decisions: [ADR-016]
files: [internal/guest/chatmcp.go, internal/guest/chatmcp_test.go, internal/guest/chat.go, internal/guest/session.go, internal/guest/testdata/chat-spike-mcp.jsonl, internal/proto/proto.go, internal/daemon/api.go, internal/daemon/term.go, web/src/lib/chat.ts, web/src/lib/chatmcp.test.ts, web/src/ChatView.svelte, web/src/McpPanel.svelte, README.md, docs/threat-model.md, CHANGELOG.md]
---

## Goal
The user adds and removes MCP servers in the chat, and a server of .mcp.json starts only after the user approves it.

## Requirements
- claude starts with all servers of .mcp.json in disabledMcpjsonServers (--settings); before each reload the guest sends the current names with apply_flag_settings.
- An approval holds the session directory, the name and the SHA-256 of the configuration; approved servers start through mcp_set_servers with ${VAR} expanded.
- Add runs claude mcp add-json with an argv; remove runs claude mcp remove; then the guest reloads. A server that the user adds to the project scope is approved.

## Acceptance
claude starts with each server of .mcp.json in disabledMcpjsonServers; the list shows it as Approval necessary with its command; Approve starts it through mcp_set_servers with ${VAR} expanded, the next chat of the repo starts it at once, and a changed configuration needs a new approval (TestMCPApproveStartsServerAndSurvivesRestart). A reload sends the current names before reload_plugins (TestMCPReloadGatesNewServers). Add checks name, scope, transport, command, URL, environment and headers (TestCheckMCPAdd); remove takes only a server of local, user or project (TestMCPRemoveScope). Checked against Claude Code 2.1.353: a server of .mcp.json stayed off until Approve. make test passes.
