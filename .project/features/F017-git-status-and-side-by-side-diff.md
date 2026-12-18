---
id: F017
title: Git status and side-by-side diff
status: done
phase: P06
tags: [web, editor, git]
decisions: []
files: [internal/guest/git.go, internal/guest/git_test.go, internal/guest/guest.go, internal/proto/proto.go, internal/daemon/files.go, internal/daemon/api.go, web/src/lib/git.ts, web/src/lib/git.test.ts, web/src/lib/monaco.ts, web/src/Editor.svelte, README.md]
---

## Goal
The file tree marks changed files from git status, and a diff view shows a file against HEAD side by side.

## Requirements
- The guest runs git status --porcelain=v2 and git show HEAD:PATH in /work; no git runs on the host.
- The diff view uses the Monaco diff editor.

## Acceptance
The guest runs git status --porcelain=v2 -z and git show HEAD:PATH in /work with no shell, core.fsmonitor off and GIT_OPTIONAL_LOCKS=0; no git runs on the host. TestGitStatusAndHead covers modified, deleted, renamed (with a space), untracked, staged, HEAD read, a file not in HEAD and a refused ../ path. GET /v1/repos/{id}/git/status and /git/head. In the browser on a test repo: the tree marks a.txt M and untracked.md ?, Changes lists both with the branch, a click opens the Monaco diff editor side by side (HEAD alpha/beta/gamma against alpha/BETA changed/gamma/delta, 7 change marks), Edit switches back, no CSP violation. make test passes.
