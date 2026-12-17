---
id: ADR-003
title: Policy and state live only on the host
status: accepted
date: 2026-12-18
tags: [state, security]
superseded_by:
files: []
---

## Context
The agent can write every file in the repo, so a policy file there is a way to grant itself access. aibox reads egress.allowlist and services from .aibox.yaml.

## Decision
No file in a repo changes network, filesystem or secret access. State is JSON files under the XDG state directory, mode 0600, written by temp file and rename, plus an append-only audit.jsonl. No database. Podman labels io.aditor.* are the truth for container ownership. One timer wheel ends all grants, and the daemon drops expired grants at start before any proxy listener opens.

## Consequences
Every grant comes from the user through the daemon. A repo setting needs the UI or the CLI. State has a version field for upgrades.
