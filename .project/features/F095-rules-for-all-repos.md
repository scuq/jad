---
id: F095
title: Rules for all repos
status: done
phase:
tags: [egress, web]
decisions: [ADR-027, ADR-001]
files: [internal/egress/manager.go, internal/egress/rule.go, internal/egress/egress_test.go, internal/daemon/api.go, cmd/jad/egress.go, cmd/jad/main.go, web/src/NetworkPanel.svelte, web/src/RequestBar.svelte, web/src/HostDrawer.svelte, web/src/lib/egress.ts, web/src/lib/egress.test.ts, internal/guest/jadskill/SKILL.md, README.md, CHANGELOG.md, docs/threat-model.md]
---

## Goal
The user answers a common target one time for all repos, and sees which rules hold for one repo and which for all.

## Requirements

## Acceptance
TestRulesForAllRepos (race detector on): a rule for all repos refuses the lifetime stop; with two repos waiting for the same target, one AnswerAll lets both through and leaves no request; each repo, also a third, lists the rule and Rules(AllRepos) gives the defaults and it; a repo cannot revoke it from its own path; Share moves a rule of repo1 with its end and repo2 then connects, refuses a rule of another repo and a rule with stop; the revoke for all repos refuses repo2 again, and after a restart the shared rule stays and the revoked one is gone. vitest covers ruleScope, rulePath, and allLifetimes. svelte-check 0 errors, make check passes. Not checked in a browser or with a real container.
