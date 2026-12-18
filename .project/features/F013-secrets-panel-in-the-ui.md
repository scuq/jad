---
id: F013
title: Secrets panel in the UI
status: planned
phase: P05
tags: [web, secrets]
decisions: []
files: []
---

## Goal
The workbench shows the secrets of the store, the grants of the selected repo with end times, the waiting secret requests, and the AI login of each repo, with add, remove, grant, revoke, allow and deny.

## Requirements
- A value is typed into a password field and never shown again.
- Waiting secret requests show on each screen, as egress requests do.
- The panel says that an agent that read a secret can keep it.
- Remove asks for confirmation and names the repos that hold a grant.

## Acceptance
