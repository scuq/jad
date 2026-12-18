---
id: F018
title: Git mode for each repo in the CLI and the UI
status: done
phase: P07
tags: [git, security, web]
decisions: []
files: [internal/registry/registry.go, internal/podman/podman.go, internal/daemon/spec.go, internal/daemon/daemon.go, internal/daemon/login.go, internal/daemon/api.go, internal/daemon/daemon_test.go, cmd/aditor/login.go, cmd/aditor/main.go, web/src/RepoSettings.svelte, web/src/Workbench.svelte, web/src/lib/types.ts, README.md]
---

## Goal
Change the git mode of a repo (read-only, guarded, read-write) from the CLI and the Repo settings in the page; it applies at the next start.

## Requirements
- aditor git-mode REPO MODE and PUT /v1/repos/{id}/git-mode; the audit log records each change.
- The page says that the mode applies at the next start, and shows the mode of the running container apart from the saved one.
- guarded keeps .git/hooks and .git/config read-only; read-only mounts all of .git read-only.

## Acceptance
aditor git-mode REPO MODE and PUT /v1/repos/{id}/git-mode set the mode, refuse an unknown mode with 400 and record repo.gitmode in the audit log. The container label io.aditor.gitmode gives run_git_mode in the status; the CLI and the Settings view say when the container runs with another mode (or comes from an older aditor). TestSetGitModeAppliesAtStart. On a test repo in read-only mode after a restart: touch /work/.git/probe fails with Read-only file system and git status still works. Browser: the Settings view shows the saved mode checked, the warning for the running mode, a change by radio button, and no CSP violation. make test passes.
