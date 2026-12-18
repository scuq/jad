---
id: F009
title: Network panel: egress requests, rules and log
status: done
phase: P04
tags: [web, egress]
decisions: [ADR-001]
files: [internal/egress/, internal/daemon/api.go, cmd/aditor/egress.go, cmd/aditor/main.go, web/src/, README.md]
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
In headless Firefox against rillas: a curl to example.com shows the request bar with host, port, waiting count and a countdown, and the rail mark. Allow with 5m lets curl get 200. The Network view shows rules with end time, source and open count. Extend moves the end to 1 h. The allow form adds a 15m rule. Revoke of a rule with a slow download says it closed 1 open connection, and curl ends. A request with no answer is refused after 30 s, and the log shows the reason. egress tests cover Extend, the open count and the deadline. make test passes.
