---
id: F032
title: Log in to Claude and Codex from the workbench
status: done
phase: P07
tags: [secrets, ai]
decisions: [ADR-006]
files: [internal/daemon/loginrun.go, internal/daemon/loginrun_test.go, internal/daemon/daemon.go, internal/daemon/term.go, internal/daemon/topics.go, internal/daemon/api.go, web/src/SecretsPanel.svelte, web/src/Workbench.svelte, web/src/lib/sessions.ts, README.md, docs/threat-model.md]
---

## Goal
A Log in button for Claude and Codex runs the subscription login in a terminal of a repo container and stores the result as the login for all repos, with no tool on the host.

## Requirements

## Acceptance
Unit tests: a run reads the token or the Codex login file between markers from the output, stores it as the login for all repos, and removes the session and its buffer; a run without a login fails, keeps its output and sets no login; the sign-in link counts only for the hosts of the agent, with no user info and no port; the code goes into the run with Enter, a code with two lines is refused; Cancel ends the run and removes it; a run that the daemon does not track after a restart ends at the next connect of the guest; race detector clean. In Firefox on a test repo: Log in for Claude and for Codex show the steps in the Secrets view, with the claude.ai sign-in link and a code field, and the auth.openai.com device page with a real device code from OpenAI; Cancel ended both runs and removed their sessions; no token in the audit log. Not tested: a full login, which needs the account of the user.
