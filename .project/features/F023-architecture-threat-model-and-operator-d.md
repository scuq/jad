---
id: F023
title: Architecture, threat model and operator docs
status: done
phase: P07
tags: [docs]
decisions: []
files: [docs/architecture.md, docs/threat-model.md, docs/operator.md, README.md]
---

## Goal
docs/ explains the architecture, the threat model and the operation, and a chaoz reference note records the reusable parts.

## Requirements
- docs/architecture.md, docs/threat-model.md, docs/operator.md in the scraibe standard, lint clean.
- The README describes every command, flag, topic and grant.
- One chaoz reference note with the reusable solutions and their tests.

## Acceptance
docs/architecture.md (parts, sockets, network, secrets, files, folder grants, web, state, decisions), docs/threat-model.md (assets, attackers, controls per boundary with the test of each, risks that stay) and docs/operator.md (install, add a repo, daily approvals, update, backup, fault finding, remove), each with a BLUF and 0 hard findings of ste-lint. The README gains --write and the folder lifetimes in Options, the docs in See also, and a BLUF of the current state; every CLI flag is in Options. chaoz: reference note 'Live read-only folder mount into a running rootless podman container in Go' (#ref/go, Tests integration, Security tested) and repository note #repo/aditor. make test passes.
