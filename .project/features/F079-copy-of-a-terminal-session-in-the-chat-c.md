---
id: F079
title: Copy of a terminal session in the chat copies only the commands
status: done
phase:
tags: [web, chat]
decisions: []
files: [web/src/CodeBlock.svelte, web/src/lib/markdown.ts, web/src/lib/markdown.test.ts, CHANGELOG.md]
---

## Goal
A command block in the chat pastes into a shell as it is: the copy has no prompts and no output.

## Requirements

## Acceptance
sessionLines splits a console block into prompts ($, #, %, user@host:~$), commands, continuation lines after a backslash, and output; a sh or bash block counts only when its first line starts with $ , and # stays a comment there. The copy button copies only the commands; the prompts are user-select: none. Unit tests cover the block of the RHEL test (two commands, continuations, output, a root prompt), a user@host prompt, and blocks that stay as they are. svelte-check and vitest pass.
