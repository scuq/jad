---
id: F019
title: Host folder grants with end times
status: planned
phase: P07
tags: [folders, security, web]
decisions: []
files: []
---

## Goal
Give a repo a host folder below the home directory, read-only or read-write, for a lifetime, without a restart of the container.

## Requirements
- The folder shows at /folders/NAME through a shared mount under podman unshare (docs/spikes.md); expiry and revoke unmount it.
- Lifetimes as for egress rules; grants persist on the host; stop grants end with the container.
- Refuse a folder outside the home directory, the config and state directories of aditor, and a folder that holds the repo.
- CLI aditor folder ls|grant|revoke|extend, API and a Folders view; the audit log records each grant and revoke.

## Acceptance
