---
id: ADR-025
title: The guest gives the agents a jad skill
status: accepted
date: 2026-12-24
tags: [skills, agents]
superseded_by:
files: []
---

## Context
Agents in a repo container do not know its limits: no network without a rule, no sudo, no podman, a read-only .git/config, and the helpers creds, request, ssh NAME-test. They retry blocked downloads or ask for things that jad cannot do. The host skills are a read-only mount (ADR-009), so jad cannot add a skill there.

## Decision
- The guest binary embeds internal/guest/jadskill/SKILL.md and writes it at each start of a container guest, not a host guest: to ~/.codex/skills/jad for Codex, and as the plugin ~/.local/share/jad/claude-plugin for Claude Code.
- The guest adds --plugin-dir with that directory to each claude and chat session that it starts. A claude that a shell starts gets no plugin.
- The skill is on for each container, also with the host skills off. It names what the agent can do, what it must ask the user for, and what it cannot do.
- The text comes with the guest, so it changes with jad and needs no image build.

## Consequences
Each feature that changes what an agent in a container can do must change SKILL.md in the same commit. The agent can edit or delete its copy, and the next start of the guest writes it again. The skill costs one description line in the context of each session until the agent loads it.
