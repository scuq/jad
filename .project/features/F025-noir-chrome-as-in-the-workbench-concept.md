---
id: F025
title: Noir chrome as in the workbench concept
status: done
phase: P07
tags: [web, theme]
decisions: []
files: [web/src/app.css, web/src/Workbench.svelte, web/src/TermView.svelte, web/src/lib/monaco.ts, web/src/Editor.svelte, web/src/main.ts, web/package.json]
---

## Goal
The workbench chrome follows the aibox Noir concept: top bar with logo and commands, repo rail with status dots, underlined tabs, a full status bar, the Monaco and xterm.js palettes, and a bundled JetBrains Mono.

## Requirements

## Acceptance
Checked in Firefox on ping after a daemon restart: the top bar, the REPOS rail with dots and session counts, crimson view and file tab underlines, amber session tab underline, the status bar, the Monaco token colors and the terminal palette show; JetBrains Mono loads from the page origin with no CSP violation; svelte-check, biome and 26 vitest tests pass; ping and rillas kept running.
