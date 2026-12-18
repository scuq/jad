---
id: F008
title: Folder browser and repo actions in the UI
status: planned
phase: P04
tags: [web]
decisions: []
files: []
---

## Goal
A folder browser below the home directory adds a repo from the UI. The rail can also remove a repo, with an option to remove its volumes, after a confirmation.

## Requirements
- GET /v1/fs?path= lists only directories below the home directory, refuses .. and a symlink out of home, marks a directory with .git.
- The dialog shows the path, the subdirectories and Add.
- Remove asks for a confirmation that names the repo and says what is lost with --volumes.
- Go tests for the fs endpoint, vitest for the path helpers.

## Acceptance
