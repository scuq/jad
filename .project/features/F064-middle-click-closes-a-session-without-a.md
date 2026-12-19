---
id: F064
title: Middle click closes a session without a question unless Claude works
status: done
phase:
tags: [web]
decisions: []
files: [web/src/Workbench.svelte, web/src/lib/sessions.ts, web/src/lib/layout.test.ts, README.md, CHANGELOG.md]
---

## Goal

## Requirements

## Acceptance
A middle click on a session tab asks first only when claudeActive is true: a chat that works or waits, or a running Claude terminal UI. Shell, codex, ready or ended sessions close at once. Close in the context menu still asks for each running session. claudeActive has a unit test.
