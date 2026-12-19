---
id: ADR-017
title: Janitor removes only safe items and never under a running container
status: accepted
date: 2026-12-19
tags: [state, security]
superseded_by:
files: []
---

## Context
Rebuilds of the image, aditor leftovers, removed repos, tool caches and Claude data in the home volumes, and build outputs in the checkouts fill the disk. A home volume also holds the logins and the history of a repo, and a host repo uses the own ~/.claude of the user.

## Decision
The janitor reports and cleans only on a request of the user; nothing runs by itself. Each item has a safe flag. A clean with --safe removes only safe items; an unsafe item (a home volume, an aditor volume, a build output) goes only when the user names its ID. The janitor never removes a file in the home volume of a repo whose container runs. It never removes data of a host repo: it only reports it. Each removal goes to the audit log.

## Consequences
A new kind of item must set its safe flag and its running-container guard. A scheduled clean needs a new decision. Running pieces are only reported; the janitor does not stop processes.
