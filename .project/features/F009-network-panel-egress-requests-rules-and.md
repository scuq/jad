---
id: F009
title: Network panel: egress requests, rules and log
status: planned
phase: P04
tags: [web, egress]
decisions: [ADR-001]
files: []
---

## Goal
The network panel shows the waiting egress requests of all repos with allow and deny and a lifetime, and for the selected repo its rules with revoke and extend, and its connection log. A waiting request is visible on each screen, because it ends after 30 seconds.

## Requirements
- Topics egress.requests, egress.rules/ID, egress.log/ID.
- A request shows repo, host, port, waiting connections and a countdown. Allow offers 5m, 15m, 1h, stop, permanent.
- Rules show their end time and source. Revoke asks for no confirmation; it closes connections, which the panel says.
- Refused log entries show the reason.
- The rail marks a repo with a waiting request.

## Acceptance
