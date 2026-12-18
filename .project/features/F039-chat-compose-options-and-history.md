---
id: F039
title: Chat compose options and history
status: done
phase: P07
tags: [web, ai, guest]
decisions: [ADR-010, ADR-011]
files: [internal/proto/proto.go, internal/version/version.go, internal/guest/chat.go, internal/guest/chat_test.go, internal/guest/history.go, internal/guest/history_test.go, internal/guest/session.go, internal/guest/guest.go, internal/guest/testdata/chat-spike2.jsonl, internal/guest/testdata/chat-transcript.jsonl, internal/guest/testdata/chat-spike-agents.jsonl, internal/daemon/daemon.go, internal/daemon/api.go, internal/daemon/term.go, internal/daemon/daemon_test.go, internal/daemon/term_test.go, web/src/ChatView.svelte, web/src/PastChats.svelte, web/src/lib/chat.ts, web/src/lib/chat.test.ts, web/src/Workbench.svelte, docs/spikes.md, README.md, CHANGELOG.md]
---

## Goal
The chat has the compose options of the Claude Code extension: a mode menu with Manual, Accept edits, Plan and Auto, Shift+Tab to switch modes, the model, the effort, Ultracode, file attachments, and a history of past chats that resumes one.

## Requirements
- Guest: new ChatCmd ops for model, effort and ultracode; send takes attachments; the guest builds every control request and checks each value against a fixed list or limit. A chat can start with a resume id of a past chat of the same repo; the guest lists past chats from the transcripts of claude.
- Daemon: passes the new ops; audit log gets mode, model, effort, ultracode and resume, never message text or file content. An endpoint lists past chats.
- Web: compose bar like the extension: mode menu with Auto, effort slider, Ultracode toggle, model picker, attach button and paste/drop; Shift+Tab cycles the modes; a history list opens a past chat.
- Protocol and shapes pinned by a spike fixture; bypassPermissions stays refused.
- Web: an agent map of the agents that Claude starts (state, type, background, asked and answering model, usage, summary); their messages stay out of the chat. A prompt cache indicator with the minutes until the cache expires.

## Acceptance
Spike against Claude Code 2.1.352 pins set_model, apply_flag_settings effortLevel and ultracode, set_permission_mode auto, attachments, resume and transcripts, and the agent and cache lines (chat-spike2.jsonl, chat-spike-agents.jsonl). Guest protocol 3 builds every control request from checked values and refuses bypassPermissions and dontAsk. Two reviewers and a third review of the agent map found defects; all are fixed. make check passes. Playwright against a real daemon and container, 31/31: Shift+Tab cycles Manual, Accept edits, Plan, Auto; Alt+P switches Plan and Auto; the mode menu with 4 modes, effort and Ultracode; the model list and Haiku; a text attachment that Claude reads; a background agent on haiku in the agent map with its model, state, usage and report and no bubbles for its lines; the cache indicator; a reload keeps mode, model, messages, agents and cache; after a container restart a past chat resumes with its old messages and its memory.
