---
id: F043
title: Restartable copy of the aditor home volumes
status: done
phase:
tags: [release]
decisions: [ADR-012]
files: [internal/podman/podman.go, internal/podman/cli.go, internal/podman/fake.go, internal/daemon/legacy.go, internal/daemon/legacy_test.go, cmd/jad/daemon.go, CHANGELOG.md]
---

## Goal
The copy of an aditor home volume survives a stop: the start timeout of systemd ended a copy of 1.7 GB, and the next start kept the part copy as the new home volume.

## Requirements

## Acceptance
A copy target has the label io.jad.copy-of; a done file in the repo state marks the end of the copy. A start without the done file removes a labelled target and copies again; a home volume without the label stays (TestMigrateLegacy). The daemon sends EXTEND_TIMEOUT_USEC every 20 s while it moves the volumes.
