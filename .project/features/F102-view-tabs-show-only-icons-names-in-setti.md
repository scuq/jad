---
id: F102
title: View tabs show only icons, names in settings
status: done
phase:
tags: [web, icons]
decisions: []
files: [web/src/PixelIcon.svelte, web/src/Workbench.svelte, web/src/ViewPrefs.svelte, web/src/RepoSettings.svelte, web/src/lib/prefs.svelte.ts, CHANGELOG.md]
---

## Goal
The tab strip shows only the pixel icons with the name on hover. A browser setting in the Settings view shows the names. Ports gets its icon from the chaoz note.

## Requirements

## Acceptance
All nine view tabs show only their pixel icon, ports included from the chaoz note, with the name in title and aria-label. ViewPrefs.svelte in the Settings view (also for host repos) has Show the names of the view tabs, kept in localStorage jad.tabLabels, off by default. A Playwright render shows the ports icon at 16 px and 32 px. svelte-check, biome, vitest, and make test pass.
