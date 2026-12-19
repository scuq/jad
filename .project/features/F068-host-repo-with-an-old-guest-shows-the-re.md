---
id: F068
title: Host repo with an old guest shows the restart notice
status: done
phase:
tags: [chat, daemon]
decisions: []
files: [internal/daemon/host.go, internal/daemon/launchd.go, internal/daemon/daemon.go, internal/daemon/host_test.go, web/src/Workbench.svelte, web/src/McpPanel.svelte, web/src/ChatView.svelte, README.md, CHANGELOG.md]
---

## Goal
A host repo whose systemd or launchd unit runs the guest of an older build is marked guest_old, so the chat shows the restart notice and sends no MCP ops to it.

## Requirements

## Acceptance
GET of a host repo gives guest_old true when the program of its unit differs from the guest path of the daemon (TestHostRepo). parseExecStart and parseLaunchdProgram read the program path (TestParseExecStart). The status bar shows 'older guest: restart the repo'. make test passes.
