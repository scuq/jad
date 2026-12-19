---
id: F057
title: Chat: skill text in a closed Skill row
status: done
phase:
tags: [chat]
decisions: []
files: [web/src/lib/chat.ts, web/src/lib/chat.test.ts]
---

## Goal
If Claude loads a skill, the chat shows the text of the skill in the Skill row, closed by default, and no user bubble.

## Requirements

## Acceptance
A user line with isSynthetic or isMeta after a Skill row, or a text that starts with 'Base directory for this skill:', goes into the result of the last Skill row and makes no user item. The test in web/src/lib/chat.test.ts passes, and npm run check passes.
