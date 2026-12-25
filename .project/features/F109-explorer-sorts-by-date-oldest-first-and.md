---
id: F109
title: Explorer sorts by date, oldest first, and the sort is changeable
status: done
phase:
tags: [web, editor]
decisions: []
files: [internal/proto/proto.go, internal/guest/files.go, web/src/lib/editor.ts, web/src/lib/editor.test.ts, web/src/lib/prefs.svelte.ts, web/src/Editor.svelte, README.md, CHANGELOG.md]
---

## Goal
The explorer sorts the files of a directory by modification time, oldest first by default. The user can switch to newest first or to a natural sort by name.

## Requirements

## Acceptance
fs.list gives mtime (ms since the epoch) for each entry. The explorer sorts directories first, then oldest first by default; the sort button cycles oldest, newest, and name (numeric collation, PHASE-30 before PHASE-128) and localStorage jad.fileSort keeps the choice. Entries without mtime, from an older guest, sort by name. vitest covers sortEntries, go test ./internal/guest passes, svelte-check 0 errors. Not checked in a browser.
