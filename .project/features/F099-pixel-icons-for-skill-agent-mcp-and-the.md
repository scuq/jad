---
id: F099
title: Pixel icons for skill, agent, MCP, and the repo actions
status: done
phase:
tags: [web, icons]
decisions: []
files: [web/src/PixelIcon.svelte, web/src/Workbench.svelte, web/src/ChatView.svelte, web/src/ElicitCard.svelte, CHANGELOG.md]
---

## Goal
Apply the chaoz note of the jad pixel icons: skill, agent, MCP, share, start, and stop as 16x16 pixel SVG paths in one component.

## Requirements

## Acceptance
PixelIcon.svelte holds the six paths of the chaoz note (skill, agent, mcp, share, start, stop) at 16 px with crispEdges. The repo row start, stop, and share buttons, the chat header chips, the agents button, and ElicitCard use it. Hover and busy colors map to --success, --claude, and --attention. A Playwright render at 16 px and 32 px shows all six icons. svelte-check, biome, and make check pass.
