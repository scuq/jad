---
id: F002
title: Spikes for the four design risks
status: done
phase: P01
tags: []
decisions: [ADR-001, ADR-002]
files: [docs/spikes.md]
---

## Goal
Prove or refute on this host: a proxied request from a --network none container over a unix socket on a read-only mount; a PTY of a pid 1 guest that survives a daemon restart; containers that survive a restart of the systemd user unit; a live bind mount into a running container.

## Requirements

## Acceptance
docs/spikes.md gives the result of all four spikes. All passed. ADR-001 to ADR-004 are accepted. Two results changed the design: containers start through systemd-run --user --scope, and a folder grant uses a shared mount under podman unshare.
