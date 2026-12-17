---
id: F003
title: Guest protocol, guest sessions, guest client
status: done
phase: P02
tags: []
decisions: [ADR-002]
files: [internal/proto/, internal/guest/, internal/guestclient/, cmd/aditor-guest/]
---

## Goal
A framed protocol between daemon and guest, the guest as process 1 with pseudoterminal sessions that outlive a connection, the egress pipe, and the daemon-side client.

## Requirements
Frames have a size limit. A session keeps a bounded replay buffer. After a reconnect the daemon gets the buffer of each session once, then live output, with no gap and no duplicate. The guest reaps orphan processes. SIGTERM ends all sessions.

## Acceptance
internal/proto frames with a 1 MiB limit; internal/guest as process 1 with pseudoterminal sessions, a 512 KiB replay buffer, orphan reaping and the egress pipe; internal/guestclient for the daemon. Tests with -race prove: a session keeps its shell state across two daemon connections, the replay gives old output once, resize, signal, exit event and remove work.
