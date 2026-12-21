---
id: F082
title: An open window offers a reload after an upgrade of jad
status: done
phase:
tags: [web]
decisions: []
files: [web/src/lib/update.ts, web/src/lib/update.test.ts, web/src/Workbench.svelte, CHANGELOG.md]
---

## Goal
After an upgrade, a window that stayed open tells the user that it runs the old client and reloads on a click.

## Requirements

## Acceptance
The workbench compares the entry script of its page with the one in /index.html of the daemon (no-store, and the service worker does not answer that path) after each new event connection and on window focus. Another script shows the button 'New version of jad: Reload' in the status bar; it reloads only on a click, so unsaved editor text stays. Unit tests cover entryScript. make check passes. Not tried in the desktop app.
