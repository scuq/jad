---
id: F004
title: Daemon, registry and container lifecycle
status: done
phase: P02
tags: []
decisions: [ADR-002, ADR-003]
files: [cmd/aditor/, internal/daemon/, internal/registry/, internal/podman/, internal/audit/, internal/paths/, internal/fsutil/, internal/peercred/, assets/, README.md]
---

## Goal
aditor daemon as a systemd user unit: the repo registry, the image, start, stop and remove of containers through systemd-run --scope, the guest handshake with the SO_PEERCRED check, reconcile at start, and the audit log.

## Requirements

## Acceptance
Checked on real rootless podman with the daemon as a systemd user unit: add, start, ls, session, sessions, stop and rm --volumes work through daemon.sock. The container runs aditor-guest as process 1, has no route and no DNS, and /run/aditor, .git/hooks and .git/config are read-only while /work is writable. After systemctl --user restart, the container and shell session 1 still run and the guest reconnects. A second process in the container that dials ctl.sock is refused and audited as guest.refused. Unit tests cover the registry, audit, spec, API status codes, reconcile and the peer check.
