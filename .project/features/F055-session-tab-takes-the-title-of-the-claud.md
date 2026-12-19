---
id: F055
title: Session tab takes the title of the Claude conversation
status: done
phase:
tags: [web, guest]
decisions: []
files: [internal/proto/proto.go, internal/guest/agentcolor.go, internal/guest/agentcolor_test.go, web/src/lib/sessions.ts, web/src/lib/types.ts, web/src/lib/layout.test.ts, README.md, CHANGELOG.md]
---

## Goal
A Claude or chat tab shows the title of its conversation, as the VS Code extension does, instead of only a number.

## Requirements

## Acceptance
The guest reads ai-title and custom-title lines from the transcript of each running Claude session and chat, every 2 s, and sends the title in SessionInfo.title. The tab label is the given name, else the title (custom over ai, an empty /rename clears), else kind and number. TestColorWatch and the sessionLabel test check it.
