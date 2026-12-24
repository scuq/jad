---
id: F103
title: All settings in the Settings view, no status bar gear
status: done
phase:
tags: [web]
decisions: []
files: [web/src/ViewPrefs.svelte, web/src/RepoSettings.svelte, web/src/Workbench.svelte, README.md, CHANGELOG.md]
---

## Goal
The Settings view shows the user settings for all repos first, then the settings of the repo. The status bar loses its settings button.

## Requirements

## Acceptance
The Settings view starts with Your settings (tab names, Claude as a chat, the kind of the + button), kept in localStorage, then Settings of REPO with RepoSettings or the host note. It shows for host repos too. The status bar has no gear. svelte-check, biome, vitest, and make test pass.
