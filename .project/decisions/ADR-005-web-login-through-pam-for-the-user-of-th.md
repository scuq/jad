---
id: ADR-005
title: Web login through PAM for the user of the daemon, or a one-time ticket
status: accepted
date: 2026-12-18
tags: [auth, web]
superseded_by:
files: []
---

## Context
The workbench runs on 127.0.0.1, and other local users and local processes can connect to that port. A one-time code from aditor open alone needs a terminal for each login. farglass solved the same problem with a PAM login, a one-time ticket that becomes a __Host- cookie, strict Host and Origin checks, a rate limiter, a fixed security log form, and checks that fail closed (farglass ADR-018, ADR-021, ADR-027, ADR-042, ADR-043).

## Decision
Two ways to log in, both end in the same session cookie:
- POST /api/login checks the password of the user of the daemon through PAM (service aditor, through cgo and libpam). The browser sends no username. The conversation answers only one hidden prompt and refuses each other prompt. pam_acct_mgmt runs after pam_authenticate.
- aditor open gets a one-time ticket (32 random bytes, 60 seconds) over the control socket and opens https://127.0.0.1:PORT/#ticket=T. POST /api/session redeems it.
- The cookie is __Host-aditor with Path=/, Secure, HttpOnly, SameSite=Strict and no Max-Age. The daemon keeps only SHA-256 hashes of tickets and tokens, in memory. A session lasts 12 hours. A logout or a daemon restart ends all sessions and closes their WebSockets.
- Rate limit: one login at a time, a 2-second wait after each failure, 5 free failures, then a block of 30 seconds that doubles up to 15 minutes.
- Each request must have the Host 127.0.0.1:PORT or localhost:PORT. Each request that changes state, and each WebSocket, must have Origin https:// plus that Host.
- The CSP permits only files of the server: no inline script, so no nonce. style-src-elem permits inline style elements for xterm.js and Monaco.
- TLS 1.3 with a local CA in ~/.config/aditor/tls, name-constrained to localhost, 127.0.0.0/8 and ::1. The user trusts the CA one time.
- Each login result goes to the audit log as login or session with result and reason. No password, ticket or token goes into a log.

## Consequences
The aditor binary links libpam through cgo and is no longer static. aditor-guest stays static with CGO_ENABLED=0. Without /etc/pam.d/aditor, PAM uses /etc/pam.d/other: on Debian that is common-auth, on other systems possibly pam_deny, and then only aditor open logs in. A PAM stack with a second prompt, for example an OTP module, cannot log in through the form. The rate limiter lives in memory, so a daemon restart clears a block.
