---
id: P02
title: Daemon and container lifecycle
status: in_progress
---

## Goal
aditord runs as a systemd user unit, knows all repos, and starts, stops, removes and reconciles their containers. The guest connects with a checked identity.

## Exit criteria
A repo container starts and stops through the daemon socket, survives a daemon restart, and the guest handshake refuses a process that is not pid 1 of the container.
