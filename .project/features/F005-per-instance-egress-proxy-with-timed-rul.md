---
id: F005
title: Per-instance egress proxy with timed rules
status: planned
phase: P03
tags: []
decisions: [ADR-001, ADR-003]
files: [internal/egress/, internal/daemon/]
---

## Goal
egress.sock for each instance: an HTTP CONNECT and HTTP proxy in the daemon with per-repo rules that end, hold-and-ask for unknown hosts, address checks, closing of tunnels at expiry, and a log of allowed and refused connections.

## Requirements

## Acceptance
