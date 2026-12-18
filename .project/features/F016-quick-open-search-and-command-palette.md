---
id: F016
title: Quick open, search and command palette
status: planned
phase: P06
tags: [web, editor]
decisions: []
files: []
---

## Goal
Ctrl-P opens a file by name, Ctrl-Shift-F searches the repo with ripgrep in the guest, and Ctrl-Shift-P lists the commands of the workbench.

## Requirements
- The guest lists the files with rg --files, which respects .gitignore.
- Search gives at most 1000 matches with path, line and text, and opens the file at the line.

## Acceptance
