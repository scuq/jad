---
id: F012
title: AI login for each repo from the store
status: planned
phase: P05
tags: [secrets, ai]
decisions: [ADR-004]
files: []
---

## Goal
Each repo names the secret that holds its Claude login and its Codex login. The daemon puts the value into the environment of an agent session only, so the login of one repo never reaches another.

## Requirements
- Kinds: a claude setup-token token as CLAUDE_CODE_OAUTH_TOKEN, an Anthropic API key as ANTHROPIC_API_KEY, an OpenAI API key as OPENAI_API_KEY.
- The setting is on the host, never in the repo. A shell session gets no login.
- Each repo keeps its own home volume; nothing is shared between repos.
- If the login secret is missing, the agent session does not start and the reason says which secret.

## Acceptance
