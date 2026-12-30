---
id: F111
title: The desktop app logs in again when the session ends
status: done
phase:
tags: [desktop, web]
decisions: [ADR-018, ADR-005]
files: [desktop/main.js, desktop/preload.js, desktop/package.json, web/src/App.svelte, web/src/lib/auth.ts, internal/web/server.go, internal/web/server_test.go, internal/pam/, cmd/jad/daemon.go, README.md, CHANGELOG.md]
---

## Goal
When the session of the web interface ends after 12 h or a daemon restart, the desktop app logs in again itself. On macOS, with no PAM, the login page is never a dead end.

## Requirements

## Acceptance
The desktop app has a preload bridge: the page calls jadDesktop.ticket() when /api/me answers 401 or the session ends, the main process runs jad open --json for a frame of the web origin only, and the page redeems the ticket. A second jad open retries on the login page. GET /api/me without a session reports password=false on a build without PAM, and the login page then hides the password field. TestLogin checks password=true. go test, make check and the desktop tests pass. Not checked on macOS or in the running app.
