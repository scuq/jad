---
id: ADR-001
title: Container has no network; daemon proxy is the door
status: accepted
date: 2026-12-18
tags: [egress, security]
superseded_by:
files: []
---

## Context
aibox uses one squid on a shared internal network. An allowed domain opens for all projects, a grant has no end, and a rule change cannot close an open tunnel. Identity is a subnet.

## Decision
Every repo container runs with --network none. aditor-guest listens on 127.0.0.1:3128 in the container and pipes each connection to egress.sock, a unix socket of the daemon on a read-only mount. The daemon runs one proxy listener for each instance. It resolves names itself, refuses loopback, link-local, private and host addresses unless a rule names them, and dials the pinned address.

## Consequences
No squid, no haproxy relay, no podman network. The socket is the identity of the instance. Rules are per repo with an end time, and the daemon closes tunnels at expiry. A daemon restart cuts open connections. A tool that ignores the proxy variables has no network. SSH needs aditor-guest connect as ProxyCommand.
