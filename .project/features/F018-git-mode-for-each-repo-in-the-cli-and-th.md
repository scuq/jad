---
id: F018
title: Git mode for each repo in the CLI and the UI
status: planned
phase: P07
tags: [git, security, web]
decisions: []
files: []
---

## Goal
Change the git mode of a repo (read-only, guarded, read-write) from the CLI and the Repo settings in the page; it applies at the next start.

## Requirements
- aditor git-mode REPO MODE and PUT /v1/repos/{id}/git-mode; the audit log records each change.
- The page says that the mode applies at the next start, and shows the mode of the running container apart from the saved one.
- guarded keeps .git/hooks and .git/config read-only; read-only mounts all of .git read-only.

## Acceptance
