---
id: F104
title: Pixel icons for the toolbars, the chat input, and log out
status: done
phase:
tags: [web, icons]
decisions: []
files: [web/src/PixelIcon.svelte, web/src/Editor.svelte, web/src/Workbench.svelte, web/src/ChatView.svelte, web/src/ToolRow.svelte, web/src/McpPanel.svelte, web/src/AddRepo.svelte, CHANGELOG.md]
---

## Goal
Apply the sixteen toolbar and composer icons of the chaoz note jad pixel icons to their real controls.

## Requirements

## Acceptance
PixelIcon.svelte holds the sixteen toolbar icons of the chaoz note and a flip prop. Editor: search, refresh, collapse-all, sidebar-toggle (flipped for show), panel-expand and panel-restore. Workbench: the command search, layout-left (editor focus), layout-balanced, layout-right (agent focus), panel expand and restore, refresh for the reload notice, logout, and history for Resume a past chat. ChatView: attachment, effort, history for Past chats, send. ToolRow: command for Bash, search for Grep, tool as the fallback. McpPanel refresh, AddRepo search. A Playwright render shows all sixteen. svelte-check, biome, vitest, and make test pass.
