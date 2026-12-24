---
id: F105
title: UI refinements: palette, thin dividers, explorer icons, chat width
status: done
phase:
tags: [web, icons]
decisions: []
files: [web/src/app.css, web/src/PixelIcon.svelte, web/src/Editor.svelte, web/src/Workbench.svelte, web/src/Markdown.svelte, web/src/lib/layout.test.ts, web/index.html, web/public/manifest.webmanifest, CHANGELOG.md]
---

## Goal
Refine the UI without a redesign: the five-color palette, more contrast for inactive icons, a red selected layout, pixel folder and file icons, 1px dividers, 100ch chat prose, a charcoal title bar.

## Requirements

## Acceptance
app.css: --accent and --claude #d37768, --success #80ad96, --attention and --host #d8ba6e, --icon #a39d9d, --icon-idle #737073; .icon uses --icon, disabled --icon-idle. The selected layout preset is --accent. The explorer uses pixel folders, folder-open, and file icons, all files the same; lib/fileicon.ts is gone. Both dividers are 1px with a 7px grab area. Chat prose max-width 100ch. theme-color #242424. Checked in the running app through a headless login: screenshots of the workspace and Settings, and a drag of both dividers moved them 57 px and 58 px. svelte-check, biome, vitest, and make test pass.
