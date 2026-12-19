---
id: F062
title: Chat: spinner verbs of Claude Code
status: done
phase:
tags: [chat, web]
decisions: []
files: [web/src/lib/chat.ts, web/src/lib/chat.test.ts, CHANGELOG.md]
---

## Goal
The working line of a chat picks from the spinner verbs of Claude Code and the words of jad.

## Requirements

## Acceptance
workVerbs in web/src/lib/chat.ts has 197 words, each one time: the spinner verbs of Claude Code v2.1.42 to v2.1.337 in US spelling and the 26 words of jad. The tests of chat.test.ts and npm run check pass.
