---
id: F063
title: Session +: default kind on click, menu on long press; new tab gets the focus
status: done
phase:
tags: [web]
decisions: []
files: [web/src/Workbench.svelte, README.md, CHANGELOG.md]
---

## Goal

## Requirements

## Acceptance
A click on + starts the kind marked under 'A click on + starts' (default claude, kept in localStorage jad.plusKind). A long press (450 ms) or a right click on + opens the menu. A new session gets the focus: show() no longer writes activeSession, so the fallback tab cannot replace the new session before the sessions topic lists it.
