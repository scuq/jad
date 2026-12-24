---
id: F097
title: Host sessions use the ssh agent of the login shell
status: done
phase:
tags: [macos, host]
decisions: [ADR-014, ADR-015]
files: [internal/guest/hostpath.go, internal/guest/hostpath_test.go, README.md, CHANGELOG.md]
---

## Goal
ssh in each session of a host repo on macOS reaches the ssh agent that the shell of the user sets, such as Secretive, and its Touch ID prompt shows.

## Requirements

## Acceptance
SetHostEnv takes PATH and SSH_AUTH_SOCK from one run of the login shell (-ilc, then -lc), and sets SSH_AUTH_SOCK only if it names an existing socket. TestLoginEnvTakesTheAgentSocket: /bin/sh gives the PATH and the socket of its environment; parseSock takes only an absolute path without a line end between the markers. make check passes. Not checked on macOS with Secretive.
