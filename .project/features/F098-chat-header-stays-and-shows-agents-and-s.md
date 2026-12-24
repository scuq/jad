---
id: F098
title: Chat header stays and shows agents and skills
status: done
phase:
tags: [web, chat]
decisions: []
files: [web/src/ChatView.svelte, web/src/lib/chat.ts, web/src/lib/chat.test.ts, README.md, CHANGELOG.md]
---

## Goal
The header of the chat stays visible while the output scrolls, and shows the running agents and the loaded skills next to MCP.

## Requirements

## Acceptance
The chat header is sticky at the top of the log (top -12px over the padding, chat background, a bottom border) and wraps on a narrow pane. Next to MCP it has Agents with the running count or the total, which opens the agent map, and Skills with the count of loadedSkills, which lists the names under the header, or says that none is loaded. loadedSkills takes each Skill call once in the order of the first load (vitest). svelte-check 0 errors, make check passes. Not checked in a browser.
