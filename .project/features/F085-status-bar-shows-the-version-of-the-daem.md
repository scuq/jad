---
id: F085
title: Status bar shows the version of the daemon
status: done
phase:
tags: [web]
decisions: []
files: [web/src/Workbench.svelte, web/src/lib/update.ts, web/src/lib/update.test.ts, README.md, CHANGELOG.md]
---

## Goal
The user sees which version of jad runs, in the status bar of each window.

## Requirements

## Acceptance
The status bar shows jad and the version from GET /api/v1/status, as jad v0.3.4, and loads it again after each reconnect of the event socket, so a restart of the daemon shows the new version. versionLabel adds one v to a bare semver and keeps a git describe suffix (update.test.ts). make check passes.
