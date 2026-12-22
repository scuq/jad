---
id: F083
title: install.sh offers the network gateway
status: done
phase:
tags: [gateway, install]
decisions: [ADR-019]
files: [install.sh, cmd/jad/gatewayinstall.go, README.md, CHANGELOG.md]
---

## Goal
On Linux, install.sh installs and updates the network gateway, so a new host needs no separate sudo step.

## Requirements

## Acceptance
Tested in a Debian trixie container with systemd, podman, and sudo: without a terminal install.sh skips the gateway with rc 0; JAD_GATEWAY=1 installs the gateway in one pass, adds the sudo user to jad-users, restarts that daemon in the gateway mode, and login returns 204; a later run without JAD_GATEWAY updates the gateway binary; the answer n writes ~/.config/jad/no-gateway and the next run does not ask; the answer y installs the gateway. make check passes.
