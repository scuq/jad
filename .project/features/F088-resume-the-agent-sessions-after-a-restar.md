---
id: F088
title: Resume the agent sessions after a restart of the container
status: done
phase:
tags: [sessions, chat]
decisions: []
files: [internal/proto/proto.go, internal/guest/agentcolor.go, internal/guest/codexid.go, internal/guest/codexid_test.go, internal/daemon/reopen.go, internal/daemon/reopen_test.go, internal/daemon/daemon.go, internal/daemon/host.go, README.md, CHANGELOG.md]
---

## Goal
A restart of a container, as for a new version of jad, keeps the open Claude chats, Claude terminal UIs, and Codex sessions with their conversations.

## Requirements

## Acceptance
The guest reports SessionInfo.Resume: the Claude session id for a chat and a Claude terminal UI, and for Codex the UUID of the rollout file that a process of its group keeps open (TestOpenRollout). The daemon writes reopen.json with kind and id at Stop and at each session change outside a stop, and a new start resumes each entry: a chat through the guest, claude with --resume ID, codex with resume ID, then removes the file (TestReopenResumesAgentSessions: a codex session with an open rollout comes back as 'codex resume ID' after Stop and Start; a shell does not). TestChatResume still passes. make check passes.
