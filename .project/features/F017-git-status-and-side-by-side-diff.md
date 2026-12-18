---
id: F017
title: Git status and side-by-side diff
status: planned
phase: P06
tags: [web, editor, git]
decisions: []
files: []
---

## Goal
The file tree marks changed files from git status, and a diff view shows a file against HEAD side by side.

## Requirements
- The guest runs git status --porcelain=v2 and git show HEAD:PATH in /work; no git runs on the host.
- The diff view uses the Monaco diff editor.

## Acceptance
