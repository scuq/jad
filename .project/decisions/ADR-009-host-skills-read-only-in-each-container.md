---
id: ADR-009
title: Host skills read-only in each container
status: accepted
date: 2026-12-18
tags: [skills, security]
superseded_by:
files: []
---

## Context
Claude Code reads skills from ~/.claude/skills and Codex from ~/.agents/skills (also $CODEX_HOME/skills, where it writes its own .system skills). The user keeps skills on the host and wants them in the repo containers. A skill is instructions and scripts that an agent follows, so a writable shared skill would let an agent in one repo steer the agents of all repos. A bind mount below the home volume makes missing parents such as ~/.claude owned by root, which breaks the agent.

## Decision
- Each container gets host ~/.claude/skills at /skills/claude and host ~/.agents/skills at /skills/agents, read-only, when the host directory exists. Symlinks of the host directory are resolved at the start.
- The guest links ~/.claude/skills and ~/.agents/skills to them at its start, as the agent user. It leaves a directory or another link of the agent in place, and removes its own link when the mount is gone.
- The mount is on for each repo; the repo setting skills (no_skills in repos.json) turns it off at the next start. The container label io.aditor.skills shows the state of a running container.
- ~/.codex/skills is not mounted: Codex writes into it.
- ~/.claude, ~/.codex and ~/.agents join the folder-grant deny list: they hold settings, hooks and skills that run code on the host.

## Consequences
Skills change on the host and show at once in each running container; no container can change them. A link in a skill that points outside the skills directory does not resolve in the container. A folder grant of ~/.claude or of a host skill is refused. A user who wants other skills for the containers points ~/.claude/skills elsewhere on the host or turns the mount off for a repo.
