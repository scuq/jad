---
id: F080
title: Filter of the repo list
status: done
phase:
tags: [web]
decisions: []
files: [web/src/Workbench.svelte, web/src/lib/repofilter.ts, web/src/lib/repofilter.test.ts, CHANGELOG.md]
---

## Goal
Find a repo in a long repo list by a part of its name, path, or state.

## Requirements

## Acceptance
The repo list shows a filter field when more than one repo is registered and the list is not collapsed. Each word must be in the name, the path, or the state (with host), in any case; the field shows the count 'N of M'; Escape clears it; a repo with a pending request stays in the list; an empty result offers Clear. Unit tests cover filterItems. svelte-check, vitest, and the build pass. Not tried in a browser.
