---
id: F036
title: Host skills in the containers
status: done
phase:
tags: [skills, security]
decisions: [ADR-009]
files: [internal/registry/registry.go, internal/daemon/spec.go, internal/daemon/daemon.go, internal/daemon/login.go, internal/daemon/api.go, internal/daemon/daemon_test.go, internal/podman/podman.go, internal/guest/, internal/folder/folder.go, cmd/aditor/login.go, cmd/aditor/main.go, web/src/RepoSettings.svelte, web/src/lib/types.ts, README.md, CHANGELOG.md]
---

## Goal
The skills of the host reach Claude Code and Codex in each repo container, read-only, so no agent can change the skills of another repo.

## Requirements
- The daemon mounts host ~/.claude/skills at /skills/claude and ~/.agents/skills at /skills/agents, read-only, if they exist, with the symlink of the directory resolved; label io.aditor.skills on or off.
- The guest links ~/.claude/skills and ~/.agents/skills to them as the agent, keeps a directory or link of the agent, and removes its own link when the mount is gone.
- aditor skills REPO on|off, PUT /v1/repos/{id}/skills and the Settings view turn the mount off and on for the next start; the audit log records repo.skills.
- Folder grants refuse ~/.claude, ~/.codex and ~/.agents.

## Acceptance
TestHostSkills: a symlinked ~/.claude/skills becomes a read-only mount of the resolved directory at /skills/claude, a missing ~/.agents/skills gets no mount, status shows run_skills on; after skills off and a restart there is no /skills mount and run_skills is off. TestLinkSkills: the guest links ~/.claude/skills, keeps the own ~/.agents/skills of the agent with one logged error, keeps the link at a second start, and removes it when the mount is gone. TestFolderGrants refuses ~/.claude. make test, svelte-check, biome and vitest pass. Not checked with real podman and a real Claude Code or Codex session.
