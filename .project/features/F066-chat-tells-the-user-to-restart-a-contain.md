---
id: F066
title: Chat tells the user to restart a container with an old guest
status: done
phase:
tags: [chat, daemon]
decisions: [ADR-016]
files: [internal/daemon/daemon.go, internal/daemon/daemon_test.go, web/src/lib/types.ts, web/src/Workbench.svelte, web/src/ChatView.svelte, web/src/McpPanel.svelte, README.md, CHANGELOG.md]
---

## Goal
A container that an older jad started runs an older jad-guest, which refuses the MCP ops. The status of the repo marks such a container, the status bar and the MCP panel tell the user to restart it, and the chat does not send MCP ops to it.

## Requirements

## Acceptance
GET of a repo gives guest_old true when the label io.jad.guest of its container differs from the hash of the embedded guest (TestHostSkills). In that state the status bar shows 'older guest: restart the container', and the MCP panel shows the restart text, sends no mcp_status, and disables Add and refresh.
