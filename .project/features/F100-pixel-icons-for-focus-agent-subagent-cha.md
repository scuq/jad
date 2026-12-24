---
id: F100
title: Pixel icons for focus agent, subagent, chat stop, plugin, and host
status: done
phase:
tags: [web, icons]
decisions: []
files: [web/src/PixelIcon.svelte, web/src/Editor.svelte, web/src/ToolRow.svelte, web/src/ChatView.svelte, web/src/PluginOffer.svelte, web/src/Workbench.svelte, web/src/app.css, CHANGELOG.md]
---

## Goal
Apply the five later icons of the chaoz note jad pixel icons, and give host execution its own gold color token.

## Requirements

## Acceptance
PixelIcon.svelte holds agent-focus, subagent, chat-stop, plugin, and host from the chaoz note. Editor Focus the agent, ToolRow Agent and Task (green while running), the chat Stop button (--claude), PluginOffer (--claude, --attention while installing), and the host chip, tag, and note use them. app.css has --host #d8ba6e for host execution in every run state. A Playwright render shows the new icons at 16 px and 32 px. svelte-check, biome, vitest, and make test pass.
