---
id: I002
title: Chat: restore history with claude --resume
status: promoted
tags: [web, ai, guest]
promoted_to: F039
---

## Idea
The chat replays only the 512 KiB buffer, so a long chat shows only its end after a reload. The VS Code extension restores a chat from the transcript .jsonl of Claude with --resume. The guest could read the transcript in the container and send it to the page.

## Why
