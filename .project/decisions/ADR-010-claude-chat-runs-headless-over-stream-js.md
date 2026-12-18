---
id: ADR-010
title: Claude chat runs headless over stream-json
status: accepted
date: 2026-12-18
tags: [ai, guest, security]
superseded_by:
files: []
---

## Context
A Claude session is the claude TUI on a PTY, drawn by xterm. The user wants a UI of their own around Claude Code: an input box, rendered messages, tool cards, diffs and permission prompts in the workbench, and the TUI kept as an option per user setting.

## Decision
A session of kind chat runs claude -p with stream-json input and output, --permission-prompts host and --permission-prompt-tool stdio, on pipes, not a PTY. The guest adds these flags itself. Permission requests come as control_request can_use_tool and are answered with control_response allow or deny; interrupt and set_permission_mode are control_requests too (docs/spikes.md). The guest owns the stream-json protocol: it relays the output lines and accepts from the browser only the commands send, perm, interrupt and mode, from which it builds the input itself. An allow answers only an open request, with the input that Claude asked for. The browser never writes raw stdin. The browser may set only the modes default, acceptEdits and plan. A localStorage setting picks which kind + claude starts; the TUI kind claude stays.

## Consequences
The stream-json shapes are pinned by a fixture from the spike and break with a CLI change of them. TUI-only slash commands do not exist in a chat. The chat output is untrusted guest data: the web renders it escaped or sanitized. The guest protocol version goes up.
