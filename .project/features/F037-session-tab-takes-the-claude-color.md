---
id: F037
title: Session tab takes the Claude /color
status: done
phase: P07
tags: [web, terminal, ai]
decisions: [ADR-002]
files: [internal/proto/proto.go, internal/guest/agentcolor.go, internal/guest/agentcolor_test.go, internal/guest/session.go, web/src/lib/types.ts, web/src/lib/sessions.ts, web/src/Workbench.svelte]
---

## Goal
When /color runs in a Claude session, the workbench tab of that session takes the same color, live and after a reload.

## Requirements

## Acceptance
The guest reads ~/.claude/sessions/PID.json and the last agent-color line of the Claude transcript every 2 s and sends session.meta; the daemon refreshes sessions/REPO and the tab shows the color as underline and icon. Unit test covers last color wins, default clears, unknown ignored, partial and long lines, a new session id and a bad id. Against the live container, the session that ran /color green reads green.
