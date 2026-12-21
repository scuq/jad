---
id: ADR-021
title: No SELinux label separation for repo containers
status: accepted
date: 2026-12-22
tags: [security, podman]
superseded_by:
files: []
---

## Context
On RHEL with SELinux enforcing, each repo container exited at start: the guest binary in ~/.local/state/jad has a home label (gconf_home_t), and SELinux refuses container_t the entrypoint (AVC denied). The repo and the other mounts are also files of the home directory.

## Decision
- Each repo container runs with --security-opt=label=disable, on each host. On a host without SELinux the option has no effect.
- jad does not relabel files (:z or :Z): that changes the labels of the repo, the guest directory, and each granted folder for all programs of the host, and no clean undo exists.

## Consequences
On an SELinux host, a repo container has no SELinux confinement. The sandbox stays the same as on Debian: --network=none, --cap-drop=ALL, no-new-privileges, the user namespace keep-id, read-only mounts, and the daemon as the only way to the network and the secrets. The threat model has no protection that comes from SELinux.
