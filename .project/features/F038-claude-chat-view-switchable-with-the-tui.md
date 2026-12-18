---
id: F038
title: Claude chat view switchable with the TUI
status: done
phase: P07
tags: [web, ai, guest]
decisions: [ADR-010]
files: [internal/proto/proto.go, internal/version/version.go, internal/guest/session.go, internal/guest/guest.go, internal/guest/chat.go, internal/guest/chat_test.go, internal/guest/testdata/chat-spike.jsonl, internal/daemon/daemon.go, internal/daemon/term.go, internal/daemon/api.go, internal/daemon/daemon_test.go, web/src/ChatView.svelte, web/src/lib/chat.ts, web/src/lib/chat.test.ts, web/src/lib/sessions.ts, web/src/lib/types.ts, web/src/Workbench.svelte, web/src/Detached.svelte, docs/spikes.md, README.md]
---

## Goal
A Claude session can run as a chat in the workbench, with its own input box, rendered messages, tool cards and permission prompts, or as the TUI, chosen by a user setting.

## Requirements
- Guest: kind chat runs claude on pipes with the chat flags; output goes through the replay buffer like terminal output; chat.cmd ChatCmd with send, perm, interrupt, mode; raw input is dropped. Protocol version 2.
- Daemon: kind chat starts claude with the login of claude; POST /v1/repos/ID/sessions/N/chat passes a ChatCmd to the guest; permission answers and mode changes go to the audit log, message text does not.
- Web: ChatView renders messages, tool cards and permission prompts from the JSON lines, escaped; it drops a partial first line after a replay. A setting picks chat or TUI for + claude.
- The stream-json shapes are pinned by internal/guest/testdata/chat-spike.jsonl.

## Acceptance
Kind chat runs claude on pipes with the chat flags and --replay-user-messages; guest protocol 2 accepts only send, perm, interrupt, mode; a control_cancel_request closes an open request in guest and view. Playwright run against a real daemon and container (21/21): the setting picks chat or TUI, a Write asks and Allow writes the file, Deny leaves no file and marks the tool card, markup in the output shows as text, mode plan and back, Stop interrupts a running Bash, a reload replays the chat with the user messages, and the TUI kind still starts. The audit log has chat.perm and chat.mode and no message text. make check passes.
