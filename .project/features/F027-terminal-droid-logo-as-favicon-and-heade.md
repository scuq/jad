---
id: F027
title: Terminal droid logo as favicon and header mark
status: done
phase: P07
tags: [web, theme]
decisions: []
files: [web/public/favicon.svg, web/index.html, web/src/Workbench.svelte]
---

## Goal
The terminal droid logo of the chaoz note is the favicon and the mark in the top bar.

## Requirements

## Acceptance
After a daemon restart, /favicon.svg answers 200 image/svg+xml, the page links it as its icon, and Firefox shows the droid at 22 px with crisp pixels in the top bar; make test passes.
