---
id: F107
title: Skills chip shows loaded of available
status: done
phase:
tags: [web, chat]
decisions: []
files: [web/src/lib/chat.ts, web/src/lib/chat.test.ts, web/src/ChatView.svelte, README.md, CHANGELOG.md]
---

## Goal
The Skills chip in the chat header shows the loaded skills of the available skills, as loaded/available, like the MCP chip.

## Requirements

## Acceptance
applyLine reads the skills list of the init line into ChatState.skills: null until init, non-string and empty entries dropped (vitest). The Skills chip shows loaded/available once init is known, else the loaded count. Its list shows all available skills, loaded ones first with the accent color. svelte-check 0 errors, make check passes. Not checked in a browser.
