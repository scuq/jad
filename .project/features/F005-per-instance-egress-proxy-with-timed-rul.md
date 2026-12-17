---
id: F005
title: Per-instance egress proxy with timed rules
status: done
phase: P03
tags: []
decisions: [ADR-001, ADR-003]
files: [internal/egress/, internal/daemon/, internal/guest/connect.go, cmd/aditor/egress.go, cmd/aditor-guest/, assets/Containerfile, internal/paths/, README.md]
---

## Goal
egress.sock for each instance: an HTTP CONNECT and HTTP proxy in the daemon with per-repo rules that end, hold-and-ask for unknown hosts, address checks, closing of tunnels at expiry, and a log of allowed and refused connections.

## Requirements

## Acceptance
Unit tests with -race: default rules, hold-and-ask with allow, deny and timeout, a one-minute deny memory, address checks (private, loopback, host, reserved; --private opens only the LAN), expiry and revoke close open tunnels, plain HTTP with hop headers removed, persistence with expired and stop rules dropped. End to end on real podman: the default rule reaches api.anthropic.com, an unknown host waits and works after egress answer allow, a denied host is refused, loopback is refused also with --private, ssh to github.com:22 goes through aditor-guest connect, a revoke ends an open tunnel within 5 ms, a stop rule survives a daemon restart and ends with the container.
