---
id: F015
title: Editor: file tree, Monaco tabs, live changes, conflict prompt
status: planned
phase: P06
tags: [web, editor]
decisions: []
files: []
---

## Goal
The workbench has an Editor view with a file tree and Monaco tabs. An agent edit reloads a clean tab and marks a dirty one; a save over a changed file asks first.

## Requirements
- Monaco loads on first use, bundled, no CDN; its theme comes from the Noir tokens.
- Tabs keep their models across view and repo switches.
- Ctrl-S saves with the hash of the last read.
- On a conflict, a dialog offers to reload, to overwrite, or to cancel.
- The CSP stays without unsafe-eval.

## Acceptance
