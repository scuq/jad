---
id: ADR-019
title: Network gateway with a root login helper and a link from each user daemon
status: accepted
date: 2026-12-20
tags: [security, web, auth]
superseded_by:
files: []
---

## Context
Each user runs a jad daemon on 127.0.0.1:7433 that checks only the password of its own user. Users want to reach their own jad from other computers through one address, with a real login. farglass solved the same problem with privilege separation (farglass ADR-003, 017, 018, 020, 021, 042).

## Decision
- jad gateway listens on the network (default 0.0.0.0:7433, previews on the next port) as the system user jad-gateway, with no privileges. It does TLS, the cookie, the Host and Origin checks, and serves the client files.
- jad login-helper runs as root from the socket unit jad-login.socket (/run/jad-login.sock, mode 0660, group jad-gateway) with no network and a strict sandbox. It does only the PAM login, the check of the group jad-users, the rate limiter for each address and each user (5 free failures, then 30 s that doubles up to 15 min), and the start of the user manager and the jad user unit of the user. It refuses root. A failure waits 2 s, and the answer does not tell if the user exists.
- In gateway mode (/etc/jad/gateway.json exists), the daemon of a user opens no TCP port. It connects to /run/jad/link.sock. The gateway takes the uid from SO_PEERCRED and refuses a user outside jad-users. One link carries all requests of the user as yamux streams; a new link of the same uid replaces the old one.
- A login gives a session cookie __Host-jad for the uid. The gateway forwards the API, the WebSockets, and the previews of that session only to the link of that uid. A logout or the end of the session closes its streams.
- Previews use the path prefix /u/UID/ on the preview port; the token of the daemon still decides.
- TLS: with cert and key in the configuration, the gateway uses them and reloads them on SIGHUP, and sends HSTS. Else the jad CA in /var/lib/jad-gateway/tls signs a certificate for the host name, each address of the host, and the loopback names.
- jad open gets its ticket from the gateway over the link. Each security check fails closed.

## Consequences
No root code parses network input. A user must run jad install one time, so that the user unit exists. Passkeys and the Debian package come later. The single-user mode on 127.0.0.1 stays the default without /etc/jad/gateway.json.
