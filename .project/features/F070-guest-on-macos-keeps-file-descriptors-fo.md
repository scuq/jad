---
id: F070
title: Guest on macOS keeps file descriptors for sessions
status: done
phase:
tags: [guest, macos]
decisions: []
files: [internal/guest/watch.go, internal/guest/watchcost_darwin.go, internal/guest/watchcost_other.go, CHANGELOG.md]
---

## Goal
On macOS, a new session in a large host repo starts. The file watcher of the guest uses at most half the open-file limit.

## Requirements

## Acceptance
The watcher of the guest counts one file descriptor for each directory and each entry in it on macOS (watchcost_darwin.go), and stops at half of RLIMIT_NOFILE; Linux keeps the limit of 20000 directories. go vet passes for darwin/arm64, and the guest tests pass. make test passes.
