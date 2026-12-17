---
id: F006
title: Web server: TLS, login, realtime hub, terminal stream
status: done
phase: P04
tags: []
decisions: [ADR-002]
files: [internal/web/, internal/auth/, internal/realtime/, internal/pam/, internal/tlsca/, internal/daemon/, internal/egress/manager.go, internal/paths/paths.go, cmd/aditor/, web/src/, Makefile, README.md, go.mod, go.sum]
---

## Goal
The daemon serves the workbench on 127.0.0.1 with TLS 1.3 from a local CA, a PAM password login and a one-time ticket from aditor open (ADR-005), Host and Origin checks, a CSP with no inline script, the JSON event socket /ws, and the binary terminal socket /ws/term with replay and flow control.

## Requirements

## Acceptance
The daemon serves https://127.0.0.1:7433 with TLS 1.3 only (TLS 1.2 refused) and HTTP/2, from a local CA that is name-constrained to localhost, 127.0.0.0/8 and ::1 (tlsca tests). Login (ADR-005): PAM password for the daemon user through cgo, with a one-time ticket from aditor open as the second way. Both give a __Host-aditor cookie (Secure, HttpOnly, SameSite=Strict). The rate limiter blocks after 5 failures and each failure waits 2 s. A logout or a restart ends the sessions and closes their WebSockets. Requests with another Host get 421 (DNS rebinding), and state changes or WebSockets with another or no Origin get 403. The CSP permits no inline script. /ws sends coalesced snapshots with seq. /ws/term attaches, sends input, resizes, replays the 512 KiB daemon buffer, and resyncs a slow browser or a guest that connects again. go test -race, svelte-check, biome and vitest pass. End to end on podman: HTTP/2 200, a rebinding Host gets 421, the ticket works once, the API works with the cookie, a wrong password is refused through the real PAM stack in 4.3 s, and container terminal output arrives over wss. After a daemon restart the old cookie gets 401 and a new session gets the screen back. The password-accept path through the host PAM stack was not run, because it needs the user's password.
