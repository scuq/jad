---
id: F012
title: AI login for each repo from the store
status: done
phase: P05
tags: [secrets, ai]
decisions: [ADR-004]
files: [internal/registry/registry.go, internal/daemon/, cmd/aditor/login.go, cmd/aditor/main.go, README.md]
---

## Goal
Each repo names the secret that holds its Claude login and its Codex login. The daemon puts the value into the environment of an agent session only, so the login of one repo never reaches another.

## Requirements
- Kinds: a claude setup-token token as CLAUDE_CODE_OAUTH_TOKEN, an Anthropic API key as ANTHROPIC_API_KEY, an OpenAI API key as OPENAI_API_KEY.
- The setting is on the host, never in the repo. A shell session gets no login.
- Each repo keeps its own home volume; nothing is shared between repos.
- If the login secret is missing, the agent session does not start and the reason says which secret.

## Acceptance
Test: SetLogin refuses a missing secret and a kind of the other agent; a claude session gets CLAUDE_CODE_OAUTH_TOKEN with the value, a shell session in the same container gets none; the audit log has no value; after the secret is removed, the claude session does not start and the error names the secret; an empty login removes the setting. In a real container with a fake token: only the claude process has the variable, process 1 and the shell do not; login ls shows the setting; the value is in no audit line, repos.json or journal line. make test passes.
