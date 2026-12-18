---
id: F026
title: Workbench visual refinement
status: done
phase: P07
tags: [web, theme]
decisions: []
files: [web/src/Workbench.svelte, web/src/Editor.svelte, web/src/TermView.svelte, web/src/HostDrawer.svelte, web/src/Detached.svelte, web/src/App.svelte, web/src/RequestBar.svelte, web/src/app.css, web/src/main.ts, web/src/lib/, web/package.json, README.md]
---

## Goal
The workbench looks and works like a native IDE in the Noir theme: a resizable layout with presets for each repo, an agent panel with named session tabs, split, rename, detach and maximize, a host control drawer, file icons, breadcrumbs, and a grouped status bar.

## Requirements

## Acceptance
Checked in Firefox on ping after a daemon restart: Inter and JetBrains Mono load; the header launcher, host control button and drawer (pending requests of all repos, grants of the repo) work; the repo list shows icons, status dots and session chips and collapses to icons; the explorer shows file icons, 24 px rows, toolbar and breadcrumbs; the agent panel shows Claude 1 with the terracotta accent, the + menu lists the three kinds, and rename opens inline; the Agent focus preset sets 0.68 of the width and is stored for the repo; no CSP violation; 33 vitest tests, svelte-check, biome and make test pass. Split and detach were not run because ping has one session.
