---
id: ADR-027
title: Rules for all repos, with an end and a revoke
status: accepted
date: 2026-12-24
tags: [egress, security]
superseded_by:
files: []
---

## Context
A user who runs many repos answers the same request in each repo: the Go module proxy, the Debian mirror, a registry. ADR-001 rejected the aibox model, where each allowed domain opens for all projects with no end and no revoke. The default rules in egress-default.txt hold for all repos, but only a hand edit of the file changes them, with no end and no audit.

## Decision
- A rule can belong to all repos: Repo is egress.AllRepos ("*") in egress.json. It has an end, a revoke, and an extend, like a rule of a repo, and it takes 5m, 15m, 1h, or permanent, never stop.
- Only an action of its own makes such a rule: Allow all repos on a request (POST /v1/egress/requests/{req} with all), For all repos on a rule of a repo (POST /v1/repos/{id}/egress/rules/{rule}/share), or --all of jad egress (POST /v1/egress/rules). Allow on a request stays a rule of the repo.
- A connection uses a rule of its repo first, then a rule for all repos, then a default rule.
- An answer for all repos also lets through the waiting requests of other repos that the new rule covers. The audit log records egress.answer with all_repos for each of those repos, and egress.share for a shared rule.
- The default rules stay as they are: a file on the host, without end.

## Consequences
One click can open a host for each repo, also for a repo whose agent the user trusts less. The end and the revoke limit that, and the Network view shows the rules for all repos in a group of their own in each repo. The per-repo topic egress.rules/ID includes the rules for all repos, so each change of one refreshes each repo.
