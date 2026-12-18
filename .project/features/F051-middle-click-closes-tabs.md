---
id: F051
title: Middle click closes tabs
status: done
phase:
tags: [web]
decisions: []
files: [internal/daemon/api.go, internal/daemon/daemon.go, internal/daemon/loginrun_test.go, web/src/Workbench.svelte, web/src/Editor.svelte, README.md, CHANGELOG.md]
---

## Goal
A middle click on a session tab or an editor tab closes it. An exited session closes at once; a running session asks first, then ends with SIGHUP and SIGKILL after 5 s.

## Requirements

## Acceptance
A middle click on a session tab or an editor tab closes it; the session tab menu has Close. An exited session closes at once; a running session asks in a Confirm dialog, then gets SIGHUP and SIGKILL after 5 s, and its exit removes it. DELETE /v1/repos/ID/sessions/N does this; TestCloseSession covers an exited session, a running one, one that ignores SIGHUP, and a missing one.
