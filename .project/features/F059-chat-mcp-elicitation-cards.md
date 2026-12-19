---
id: F059
title: Chat: MCP elicitation cards
status: done
phase:
tags: [web, ai, guest]
decisions: [ADR-016]
files: [internal/guest/chatmcp.go, internal/guest/chatmcp_test.go, internal/guest/chat.go, internal/guest/session.go, internal/guest/testdata/chat-spike-mcp.jsonl, internal/proto/proto.go, internal/daemon/api.go, internal/daemon/term.go, web/src/lib/chat.ts, web/src/lib/chatmcp.test.ts, web/src/ChatView.svelte, web/src/ElicitCard.svelte, README.md, CHANGELOG.md]
---

## Goal
When an MCP server asks the user for input, the chat shows a card with a form, and the server gets the answer.

## Requirements
- The guest keeps each elicitation request open like can_use_tool; a cancel of claude closes it.
- Accept takes values only for the properties of the schema: string, number, boolean or a list of strings. Decline and cancel send no values.
- The card shows string, number, integer, boolean, enum and multiple choice fields; for another type it offers decline only.

## Acceptance
An elicitation of the fixture shows a card with the fields of the schema in property_order; Send gives the values, Decline and Cancel give none (chatmcp.test.ts). The guest refuses a value that the schema does not name, a value of another type, a second answer, and an answer after a cancel of claude (TestChatElicit). Checked against Claude Code 2.1.353: the answer of the card reached the MCP server. Checked in headless Firefox: required field, Send and the collapsed card. make test, biome, svelte-check and vitest pass.
