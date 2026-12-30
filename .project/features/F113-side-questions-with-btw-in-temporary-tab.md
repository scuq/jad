---
id: F113
title: Side questions with /btw in temporary tabs, and sent messages show until Claude takes them
status: done
phase:
tags: [web, chat, guest]
decisions: [ADR-010]
files: [internal/guest/btw.go, internal/guest/btw_test.go, internal/guest/chat.go, internal/guest/session.go, internal/proto/proto.go, internal/daemon/term.go, web/src/lib/chat.ts, web/src/lib/chat.test.ts, web/src/ChatView.svelte, README.md, CHANGELOG.md]
---

## Goal
A message sent while Claude works shows at once until Claude reads it, so a stuck turn does not hide it. /btw asks a side question on a fork of the conversation without tools; each answer opens in a temporary tab of the chat pane and does not go into the conversation.

## Requirements

## Acceptance
The view keeps each sent message dimmed with Waiting for Claude until a later user message with its text arrives (stillPending, vitest). Op btw: the guest runs claude -p --resume ID --fork-session --no-session-persistence --tools '' --strict-mcp-config with hooks off and the question on stdin, at most 4 at a time for 5 min each, stopped when the chat ends, and emits jad_btw running then done or failed with the cost (TestBtw with a fake claude, TestParseBtw). The audit log records chat.btw without the text. The web opens a tab per side question; the tab asks the next one, x closes it. Flag parsing checked against claude 2.1.353 with an unknown session id. make check passes. No real side question run, not checked in a browser.
