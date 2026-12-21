---
id: F078
title: Narrow columns keep the editor start screen and repo chips inside
status: done
phase:
tags: [web]
decisions: []
files: [web/src/Editor.svelte, web/src/Workbench.svelte, CHANGELOG.md]
---

## Goal
In a narrow column, the actions of the empty editor and the chips of a repo row stay inside their column.

## Requirements

## Acceptance
Rendered in headless Firefox with the CSS of the components: the empty editor at column widths 140, 230, and 360 px keeps the mascot, the actions, and the count inside the column; the labels end with an ellipsis, the shortcuts and the tip hide below 220 px, and at 360 px 'Search the workspace' and Ctrl+Shift+F show in full. A repo row at 190, 240, and 360 px moves whole chips to the next line, and no chip breaks its text. svelte-check and vitest pass.
