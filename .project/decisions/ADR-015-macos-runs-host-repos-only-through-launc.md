---
id: ADR-015
title: macOS runs host repos only, through launchd
status: accepted
date: 2026-12-19
tags: [build, release]
superseded_by:
files: []
---

## Context
Users want jad on macOS. On macOS, podman runs the containers in a Linux VM (podman machine). The guest of a container reaches the daemon through unix sockets in a host directory that the container mounts, and the daemon accepts ctl.sock only from process 1 of the container (peer PID). A unix socket in a shared directory does not cross the VM boundary, and the VM has its own PIDs. The folder grants mount through podman unshare, which the podman client of macOS does not have. Host repos (ADR-014) need none of these.

## Decision
On macOS, jad runs host repos only. The release has jad-darwin-amd64 and jad-darwin-arm64, built without cgo, so there is no password login: the user logs in with jad open. The embedded guest is a darwin binary. The daemon runs as the LaunchAgent io.jad.daemon in ~/Library/LaunchAgents. Each host repo runs as the launchd job io.jad.host-ID in the gui domain of the user. The runtime directory is $XDG_RUNTIME_DIR/jad, or ~/Library/Caches/jad/run without it. peercred reads LOCAL_PEERPID and the xucred of the socket. The daemon has no container runtime: a container repo cannot be added or started. jad install trusts the local CA in the login keychain with security add-trusted-cert. jad open uses the app window of a Chromium-based browser in /Applications, else open(1).

## Consequences
A macOS host has no sandbox at all: each repo runs with all rights of the user (ADR-014). Container repos on macOS need a new guest transport and a new peer check, and so a new decision. The launchd code is built on Linux too, so its unit tests run in CI. A launchd job does not have a cgroup: a stop ends the process group of the guest, and a session with a session of its own can stay until the guest ends it.
