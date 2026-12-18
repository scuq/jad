---
id: F029
title: Folder dialog: type to filter, search below home
status: done
phase: P07
tags: [web]
decisions: []
files: [internal/daemon/fsindex.go, internal/daemon/fsindex_test.go, internal/daemon/daemon.go, internal/daemon/api.go, web/src/AddRepo.svelte, web/src/lib/fuzzy.ts, web/src/lib/fuzzy.test.ts, web/src/lib/paths.ts, web/src/lib/paths.test.ts, README.md]
---

## Goal
The folder dialog filters the current folder as you type and finds folders anywhere below the home directory, with the keyboard only.

## Requirements

## Acceptance
GET /v1/fs/index gives the folders below home breadth first, depth 6, at most 20000 or 2 s, cached 30 s, with no symlink, hidden folder, node_modules, __pycache__, site-packages, venv, go/pkg or Cargo target (fsindex_test.go). In Firefox: the field has the focus at open; 'aditor' lists ~/repos/aditor first with its Add button under 'Below the home directory'; the arrow keys move the selection; '~/repos/pi' shows ~/repos filtered; Tab completes to ~/repos/ping/; Escape clears the field and keeps the dialog open; Backspace in the empty field goes up; Escape in the empty field closes it. ~2000 folders on the real home in 0.2 s. vitest 38 tests, make test pass.
