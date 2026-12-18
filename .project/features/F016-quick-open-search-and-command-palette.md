---
id: F016
title: Quick open, search and command palette
status: done
phase: P06
tags: [web, editor]
decisions: []
files: [internal/guest/search.go, internal/guest/search_test.go, internal/guest/guest.go, internal/proto/proto.go, internal/daemon/, web/src/, README.md]
---

## Goal
Ctrl-P opens a file by name, Ctrl-Shift-F searches the repo with ripgrep in the guest, and Ctrl-Shift-P lists the commands of the workbench.

## Requirements
- The guest lists the files with rg --files, which respects .gitignore.
- Search gives at most 1000 matches with path, line and text, and opens the file at the line.

## Acceptance
Test: rg --files lists .gitignore, b.txt and src/a.go, not .git, an ignored build/ or a link out of the tree; search finds needle in b.txt and src/a.go at the right line and a column that counts ü as one character, honours case, treats a.b as a literal, takes a regex, and keeps a query like --files a query; vitest ranks the base name first. In headless Firefox on a test repo: Ctrl-P in the Editor view opens quick open, ndl ranks src/deep/needle.go first and Enter opens it; the Commands button lists Search in files; return 42 gives 1 match and a click puts the cursor on line 4; view term switches to Terminals. make test passes.
