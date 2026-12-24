---
id: F101
title: Pixel icons for the view tabs and the settings button
status: done
phase:
tags: [web, icons]
decisions: []
files: [web/src/PixelIcon.svelte, web/src/Workbench.svelte, CHANGELOG.md]
---

## Goal
Apply the eight navigation icons of the chaoz note jad pixel icons to the view tabs and the status bar gear.

## Requirements

## Acceptance
PixelIcon.svelte holds workspace, terminals, editor, network, secrets, folders, settings, and housekeeping from the chaoz note. Each view tab shows its icon with the name, the selected tab icon is --claude, and below 1200 px only the icons show, with the name in aria-label and title. Ports has no icon in the note and keeps its name. The status bar gear uses the settings icon and turns --claude on hover. A Playwright render shows the eight icons at 16 px and 32 px. svelte-check, biome, and make test pass.
