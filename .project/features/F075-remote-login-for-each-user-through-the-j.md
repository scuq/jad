---
id: F075
title: Remote login for each user through the jad gateway
status: done
phase:
tags: [security, web, auth]
decisions: [ADR-019]
files: [internal/gateway/, internal/loginhelper/, internal/auth/auth.go, internal/web/gateway.go, internal/web/server.go, internal/preview/preview.go, internal/tlsca/tlsca.go, cmd/jad/gateway.go, cmd/jad/gatewayinstall.go, cmd/jad/daemon.go, cmd/jad/open.go, cmd/jad/main.go, web/src/App.svelte, web/src/lib/preview.ts, desktop/pin.js, README.md, CHANGELOG.md]
---

## Goal
Each member of jad-users logs in to their own jad from any computer through one address, with user name and password.

## Requirements
- jad gateway runs as jad-gateway on 0.0.0.0:7433 and the next port, with TLS from the gateway CA or the certificate of the administrator (SIGHUP reload, HSTS).
- jad login-helper runs as root from jad-login.socket, accepts only the gateway as peer, checks PAM, refuses root and users outside jad-users, limits per address and per user, waits 2 s on failure, and starts the user daemon.
- The daemon with /etc/jad/gateway.json opens no TCP port and links to /run/jad/link.sock; each side checks the uid of the other through SO_PEERCRED.
- Sessions belong to one uid; the gateway forwards only to that link, strips cookies and X-Jad headers, and a logout closes the streams.
- Previews at /u/UID/ on the preview port; the login page asks for the user name; jad open and the desktop app work through the gateway.
- jad gateway install writes the user, group, binary, configuration, PAM service, and units.

## Acceptance
Test install in a Debian trixie container with systemd: jad gateway install (twice) runs jad-gateway (systemd-analyze 1.7) and jad-login (5.0). alice in jad-users logs in by user name and password; the helper starts her stopped daemon, which links over /run/jad/link.sock and opens no TCP port. alice and bob see only their own secrets. bob outside the group: login 403 and link refused. root and an unknown user get the same 401. The sixth failure from one address gets 429 with Retry-After. jad open gets a ticket over the link; logout ends the session. The certificate verifies against /var/lib/jad-gateway/ca.pem. Another Origin or Host is refused. Unit and end-to-end tests (login, API, WebSocket, logout over yamux) pass.
