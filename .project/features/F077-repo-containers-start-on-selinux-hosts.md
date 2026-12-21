---
id: F077
title: Repo containers start on SELinux hosts
status: done
phase:
tags: [podman, security]
decisions: [ADR-021]
files: [internal/podman/spec.go, internal/podman/spec_test.go, README.md, CHANGELOG.md]
---

## Goal
Repo containers start on a host with SELinux enforcing, such as RHEL 9.

## Requirements

## Acceptance
On a RHEL 9 host with SELinux enforcing, the AVC log showed container_t denied entrypoint on jad-guest (gconf_home_t), and the repo container exited with Permission denied. With --security-opt=label=disable and the same keep-id user namespace and bind mount, jad-guest from ~/.local/state/jad/guest runs in localhost/jad:latest on that host and prints its version. The threat-model suite passes with the flag on Debian. Spec test checks the flag.
