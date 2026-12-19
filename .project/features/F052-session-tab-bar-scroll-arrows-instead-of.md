---
id: F052
title: Session tab bar: scroll arrows instead of a scrollbar
status: done
phase:
tags: [web]
decisions: []
files: [web/src/Workbench.svelte, README.md, CHANGELOG.md]
---

## Goal
With many session tabs, the tab bar scrolls with < and > buttons instead of a scrollbar, and the + menu and the right-side buttons stay in view.

## Requirements

## Acceptance
With session tabs that do not fit, the tab bar shows < and > buttons at the two ends of the tab strip and no scrollbar. The buttons scroll the strip and are disabled at its ends; the mouse wheel scrolls it; a selected tab scrolls into view; the + menu and the right-side buttons stay in view. With tabs that fit, the buttons do not show.
