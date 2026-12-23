---
id: F086
title: Terminal copy, OSC 52, and links in the desktop app
status: done
phase:
tags: [web, terminal]
decisions: []
files: [web/src/TermView.svelte, web/src/lib/term.ts, web/src/lib/term.test.ts, README.md, CHANGELOG.md]
---

## Goal
The user copies a URL or text from a terminal, also from the terminal UI of Claude, and a click on a link opens the browser, also in the desktop app.

## Requirements

## Acceptance
TermView sets linkHandler: an OSC 8 link with http or https opens through window.open with noopener, which the desktop app passes to shell.openExternal; the default handler of xterm.js opened about:blank first, which the desktop app denied. Ctrl+Shift+C or Cmd+C copies the selection. An OSC 52 copy within 2 s of a key press goes to navigator.clipboard, and a read (?) gets no answer. macOptionClickForcesSelection is on. Unit tests: osc52Text, linkTarget, isCopyKey in term.test.ts. make check passes.
