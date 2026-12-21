---
id: ADR-022
title: Read-only grants of another repo, always with an end
status: accepted
date: 2026-12-22
tags: [folders, security]
superseded_by:
files: []
---

## Context
F019 refuses a folder grant for each directory that is, is in, or holds a registered repo, so an agent in one repo cannot change or read the code of another. Users work on projects that depend on each other and want the agent of one repo to read the code of the other for a time.

## Decision
- A folder grant can name the directory of another registered repo, or a directory in it. The grant is read-only: the daemon refuses --write. It has an end: 5m, 15m, 1h, or stop; the daemon refuses permanent, also on extend. The default is 1h.
- The repo of the container itself, and a directory that holds a repo, stay refused. A host repo gets no grant, as before.
- The grant record keeps the directory of the shared repo (shared). The web interface has a Share action on each repo row that makes these grants, in one or both directions.

## Consequences
During such a grant, the agent of the container reads each file of the other repo, also .git and files with secrets, and can send them where the egress rules of its repo permit. It cannot change the other repo, its hooks, or its config. The isolation between repos is the default and returns at the end of the grant without an action of the user.
