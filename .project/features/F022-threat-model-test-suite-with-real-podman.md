---
id: F022
title: Threat-model test suite with real podman
status: planned
phase: P07
tags: [security, test]
decisions: []
files: []
---

## Goal
Integration tests behind the build tag integration prove the isolation from inside a real container.

## Requirements
- No route out and no DNS without the proxy; a denied host is refused, an allowed host works, an open tunnel dies when its rule ends.
- 127.0.0.1, the host address and the UI port are not reachable through the proxy.
- A secret reads only during its grant and only in its repo; a path with .. or a symlink out of /work is refused.
- .git/hooks is not writable in guarded mode; a second process on ctl.sock is refused; make integration runs it.

## Acceptance
