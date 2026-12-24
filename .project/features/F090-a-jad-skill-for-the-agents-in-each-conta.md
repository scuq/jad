---
id: F090
title: A jad skill for the agents in each container
status: done
phase:
tags: [skills, agents]
decisions: [ADR-025]
files: [internal/guest/jadskill.go, internal/guest/jadskill/, internal/guest/jadskill_test.go, internal/guest/guest.go, internal/guest/session.go, internal/daemon/daemon_test.go, README.md, CHANGELOG.md]
---

## Goal
Claude Code and Codex in a repo container know how jad works: what they can do, what they must ask the user for, and what they cannot do.

## Requirements
- The guest of a container writes the embedded skill to ~/.codex/skills/jad/SKILL.md and to the Claude plugin ~/.local/share/jad/claude-plugin at each start.
- claude and chat sessions get --plugin-dir with the plugin.
- A host guest writes nothing and adds no flag.
- The skill text covers the files, the network, git, secrets, folders, ports, test containers, Playwright, and the limits.

## Acceptance
TestWriteJadSkill: the guest writes the skill to ~/.codex/skills/jad and the Claude plugin, writes an edited copy and a symlinked copy again without a write through the symlink, and gives no plugin for a read-only home. TestPluginArgv: claude and chat get --plugin-dir, codex, shell, and a guest without the plugin do not. TestChatSessionTakesTheClaudeLoginAndCommands sees --plugin-dir before the chat flags. In localhost/jad:latest, jad-guest run wrote the three files, and claude plugin validate reported skills: jad:jad. make check passes. Not checked: a logged-in Claude Code or Codex session that loads the skill.
