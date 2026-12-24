---
id: F091
title: The guest turns off aibox skills of a repo
status: done
phase:
tags: [skills, agents]
decisions: [ADR-025]
files: [internal/guest/aibox.go, internal/guest/aibox_test.go, internal/guest/guest.go, internal/guest/jadskill/SKILL.md, README.md, CHANGELOG.md]
---

## Goal
Skills that aibox put into a repo do not steer the agents in jad: the jad skill replaces them, and the files of the repo stay as they are.

## Requirements
- At each start, the guest of a container finds each skill in /work/.claude/skills and /work/.agents/skills whose directory name, name, or description names aibox.
- It sets each such Claude skill to off in skillOverrides of ~/.claude/settings.json, and each such Codex skill to enabled = false in a block of jad in ~/.codex/config.toml.
- It removes its own entries when the skill is gone, and does not change an entry that the user set.
- It never writes into /work. A host guest does nothing.
- The jad skill tells the agent that jad replaces aibox.

## Acceptance
TestTurnOffAibox: of four repo skills, the guest finds the three that name aibox in the directory, the name, or the description, sets the Claude one to off in skillOverrides, keeps the user's own entry for another, and writes one Codex skills.config entry with enabled = false in its block after the user's config. A second start changes nothing, the repo files stay the same, and after the skills leave the repo only the entries of the guest go. TestTurnOffAiboxBadSettings: unreadable settings.json stays as it is, with an error. TestTurnOffAiboxNothing writes no file. In localhost/jad:latest with /work read-only, jad-guest run logged both skills and wrote the settings, and codex mcp list loads the config; codex refuses a wrong skills.config entry, so it checks the block. make check passes. Not checked: a logged-in Claude Code or Codex session without the skill.
