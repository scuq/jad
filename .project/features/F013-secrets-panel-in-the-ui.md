---
id: F013
title: Secrets panel in the UI
status: done
phase: P05
tags: [web, secrets]
decisions: []
files: [web/src/, README.md]
---

## Goal
The workbench shows the secrets of the store, the grants of the selected repo with end times, the waiting secret requests, and the AI login of each repo, with add, remove, grant, revoke, allow and deny.

## Requirements
- A value is typed into a password field and never shown again.
- Waiting secret requests show on each screen, as egress requests do.
- The panel says that an agent that read a secret can keep it.
- Remove asks for confirmation and names the repos that hold a grant.

## Acceptance
In headless Firefox on a test repo: the Secrets view adds a secret from the form, clears the value field, and lists name, size and time; Grant adds a 15m grant; Set gives claude the login, and each select shows what its button uses, with claude-token first; Revoke ends the grant. A request secret from the container shows in the request bar with a countdown, the rail says asks for a secret, and Allow adds a grant with source request; in the container the request returns and creds get prints the value. Remove asks for a confirmation that names the repo with the claude login; after it, the login shows not in the store. The value is never in the page. vitest has 15 passing tests, svelte-check and biome are clean, make test passes.
