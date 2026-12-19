---
id: F067
title: Chat collapses the output of a failed tool call
status: done
phase:
tags: [chat]
decisions: []
files: [web/src/ToolRow.svelte, web/src/lib/chat.ts, web/src/lib/chat.test.ts, README.md, CHANGELOG.md]
---

## Goal
A failed tool call in the chat starts collapsed and shows the first two lines of its error under the row. A click opens the full arguments and output.

## Requirements

## Acceptance
A failed tool call starts collapsed with its red bar, icon and exit code, and shows the first two lines of its error, without the Exit code line, under the row. A click on these lines or the row opens the arguments and all of the output. errorPreview has tests in chat.test.ts; svelte-check and vitest pass.
