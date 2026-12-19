---
id: F054
title: Chat: quieter tool rows and one content indent
status: done
phase:
tags: [web]
decisions: []
files: [web/src/ToolRow.svelte, web/src/ChatView.svelte, web/src/lib/chat.ts, web/src/lib/chat.test.ts, README.md, CHANGELOG.md]
---

## Goal
Tool rows in the chat read as quiet notes: muted text, one chevron, no redundant labels or icons, and the same indent as the text of Claude.

## Requirements

## Acceptance
A shell command row shows only the command, an agent row its icon and description, other tools their icon and label. Rows are grey, one chevron at the end, 6px apart and 12px from text, and start at the indent of the prose. A running call shows an amber spinner, a failed call a red icon, bar and exit code; permission rows stay. The expanded view keeps arguments, output, time and exit code. toolHead has a unit test.
