---
id: ADR-002
title: Guest is pid 1 and owns the terminals
status: accepted
date: 2026-12-18
tags: [guest, terminal]
superseded_by:
files: []
---

## Context
A PTY that the daemon holds dies with the daemon. podman exec for each terminal and tmux in the container add moving parts, and a writable socket directory lets the agent swap a socket for a symlink to a host socket.

## Decision
aditor-guest is pid 1 of each container. It holds the PTYs with a bounded replay buffer and does the workspace work. It dials ctl.sock, which the daemon listens on, in a directory mounted read-only. The daemon accepts the connection only when SO_PEERCRED gives the pid of the container init process.

## Consequences
Sessions survive a browser close and a daemon restart. All data from the guest is untrusted input. The guest protocol is versioned, because a running container keeps its guest binary across a daemon upgrade. The daemon starts each container through systemd-run --user --scope, because conmon runs in the cgroup of the caller and dies with the unit otherwise (docs/spikes.md).
