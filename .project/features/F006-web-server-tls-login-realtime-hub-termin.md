---
id: F006
title: Web server: TLS, login, realtime hub, terminal stream
status: planned
phase: P04
tags: []
decisions: [ADR-002]
files: [internal/web/, internal/auth/, internal/realtime/, internal/daemon/, cmd/aditor/]
---

## Goal
The daemon serves the workbench on 127.0.0.1 with TLS 1.3 from a local CA, a one-time login code from aditor open, Host, Origin and CSRF checks, a CSP with a nonce, the JSON event socket /ws, and the binary terminal socket /ws/term with replay and flow control.

## Requirements

## Acceptance
