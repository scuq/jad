---
id: F108
title: Chat header shows skills and agents in use
status: done
phase:
tags: [web, chat]
decisions: []
files: [web/src/lib/chat.ts, web/src/lib/chat.test.ts, web/src/ChatView.svelte, README.md, CHANGELOG.md]
---

## Goal
While a skill or an agent is in use, the chat header shows it with a pulsing icon, and removes it when it ends.

## Requirements

## Acceptance
Under the header chips, a row shows the skills of the current turn (turnSkills: Skill calls after the last user item, vitest) while chat.busy, and the running agents (status running), each with a pulsing --success icon (opacity 0.6 to 1, 1.8 s, off under prefers-reduced-motion). The icons of the Skills and Agents chips pulse while one is in use. The row goes away when the turn and the agents end. svelte-check 0 errors, make check passes. Not checked in a browser.
