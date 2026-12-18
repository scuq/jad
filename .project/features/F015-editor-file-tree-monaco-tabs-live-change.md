---
id: F015
title: Editor: file tree, Monaco tabs, live changes, conflict prompt
status: done
phase: P06
tags: [web, editor]
decisions: []
files: [web/, internal/web/server.go, README.md]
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
In headless Firefox on a test repo: the Editor view lists a.txt, a symlink and, after an agent writes it, new.txt; a.txt opens in Monaco, loaded on first use from its own chunk; an agent change reloads the clean tab; a typed key marks the tab dirty, and a second agent change adds changed on disk; Ctrl-S opens the conflict dialog; Load from disk gives the agent text with a notice that Undo brings the old text back; the next Ctrl-S saves to disk. With style-src-attr unsafe-inline, the page logs no CSP violation and the gutter and text line up; script-src stays self with no eval. npm audit reports DOMPurify 3.4.17 in monaco-editor 0.58.0; Monaco bundles its own copy and never sets SAFE_FOR_TEMPLATES, which the advisories need. svelte-check, biome, 17 vitest tests and make test pass.
