---
id: F008
title: Folder browser and repo actions in the UI
status: done
phase: P04
tags: [web]
decisions: []
files: [internal/daemon/fs.go, internal/daemon/fs_test.go, internal/daemon/api.go, cmd/aditor/client.go, cmd/aditor/main.go, web/src/, README.md]
---

## Goal
A folder browser below the home directory adds a repo from the UI. The rail can also remove a repo, with an option to remove its volumes, after a confirmation.

## Requirements
- GET /v1/fs?path= lists only directories below the home directory, refuses .. and a symlink out of home, marks a directory with .git.
- The dialog shows the path, the subdirectories and Add.
- Remove asks for a confirmation that names the repo and says what is lost with --volumes.
- Go tests for the fs endpoint, vitest for the path helpers.

## Acceptance
GET /v1/fs lists only directories below the canonical home directory, refuses a relative path, a path with .., a path outside home, and a symlink out of home, follows a symlink inside home, and marks hidden, git, and registered directories, with at most 2000 entries (TestListDir, also through the API). The page has Add repo with a folder dialog: a path line from ~, .., show hidden, git and added tags, and Add for the current folder (off for home and for a repo that is added already). Remove shows for a stopped repo and asks for a confirmation that names the directory that stays. A checkbox also removes the home volume and the scratch directory and changes the button to Remove and delete data. The CLI takes the name of one repo as REPO. vitest covers the path helpers. make test, svelte-check, and biome pass. In headless Firefox against the installed service: the dialog listed ~ and ~/repos with git tags, added ~/aditor-e2e-f008 and selected it, and Remove with the checkbox removed it (audit repo.remove volumes true). aditor sessions rillas worked by name, and the rillas session survived the restart of the service.
