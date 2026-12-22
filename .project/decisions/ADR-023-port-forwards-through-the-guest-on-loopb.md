---
id: ADR-023
title: Port forwards through the guest, on loopback and the gateway forward origin
status: accepted
date: 2026-12-22
tags: []
superseded_by:
files: [internal/daemon/ports.go, internal/guest/ports.go, internal/web/forward.go]
---

## Context
A dev server in a container listens on its loopback, and the container has --network=none. The user wants to open it on the host, as in VS Code, also from a remote browser through the gateway. A podman port publish needs a network and a restart, and gives the port without a click of the user.

## Decision
The guest scans /proc/net/tcp and tcp6 of the container every 2 s and reports the listening ports. A forward starts only with a click of the user or jad port add, never by itself. For each connection, the daemon sends port.dial with a random token over ctl.sock; the guest dials 127.0.0.1 or ::1 in the container, connects to fwd.sock of the daemon, and sends the token as the first line. fwd.sock takes only process 1 of the container, as ctl.sock. The daemon listens on 127.0.0.1 of the host, on the same port or a free one. On the gateway, the forward origin on Port+2 needs the session cookie; /_jad/open/REPO/PORT sets the cookie jad-fwd, so the origin serves one forward at a time from its root. The gateway removes __Host-jad and jad-fwd from each request to the dev server, and from each Set-Cookie of the dev server. The daemon serves only a port with a forward, and sends the Host localhost:PORT.

## Consequences
A forwarded port is open to each process of the host on 127.0.0.1, also of another user on a shared host. Forwards end with the container, the daemon, or the user, and do not survive a daemon restart. The forward origin is same-site with the workbench, so the Origin check of the API is the defense against a page of a dev server; the API must keep it. All forwards of one browser share the cookies of the forward origin. A host repo has no forwards: its processes listen on the host. A container that started before this guest build reports no ports until a restart.
