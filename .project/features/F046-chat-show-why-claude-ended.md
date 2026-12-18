---
id: F046
title: Chat: show why Claude ended
status: done
phase:
tags: [web, ai]
decisions: []
files: [web/src/lib/chat.ts, web/src/lib/chat.test.ts, web/src/ChatView.svelte, CHANGELOG.md]
---

## Goal
When the process of a chat ends, the chat shows the last lines that Claude wrote that are not JSON, as an error on stderr, and says what to do when the claude on the path is too old for the chat flags of ADR-010, as on a host repo with an old Claude Code.

## Requirements
- The chat state keeps the last 5 output lines that are not JSON and do not end with }, each cut to 500 characters.
- The exit banner shows these lines under the exit code.
- When a line has unknown option, the banner says to update Claude Code on the host or in the image, or to use the TUI session.
- A reset of the buffer clears the lines.

## Acceptance
The chat keeps the last 5 output lines that are not JSON and shows them in the exit banner; a cut replay start, empty lines and JSON lines are skipped; an unknown option gives the hint to update Claude Code or use the TUI (chat.test.ts: stderr of the chat). Manual: claude 2.1.126 on the host prints error: unknown option '--permission-prompts' and exits 1. vitest, svelte-check and biome pass.
