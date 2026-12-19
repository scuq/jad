---
id: F053
title: Mode of new chats per repo, Auto by default
status: done
phase:
tags: [web, daemon]
decisions: []
files: [internal/registry/registry.go, internal/daemon/, cmd/jad/, web/src/RepoSettings.svelte, web/src/lib/types.ts, README.md, docs/operator.md, CHANGELOG.md]
---

## Goal
Each repo has a permission mode for new chats, Auto by default, set in the Settings view or with jad chat-mode.

## Requirements

## Acceptance
A new chat starts with --permission-mode of the repo, auto when unset; default passes no flag. PUT /v1/repos/ID/chat-mode, jad chat-mode and the Settings view set default, acceptEdits, plan, or auto, refuse other modes with 400, and write repo.chatmode to the audit log. TestSetChatMode and the chat test check it.
