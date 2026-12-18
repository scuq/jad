---
id: F030
title: Start, stop and remove on the repo rows
status: done
phase: P07
tags: [web]
decisions: []
files: [web/src/Workbench.svelte, README.md]
---

## Goal
Start, Stop and Remove of a container are icon buttons on its row in the repo list, not in the bar of the selected repo.

## Requirements

## Acceptance
In Firefox: the repo list shows Stop on running repos and Start and Remove on the stopped repo, visible on the selected row (opacity 1) and hidden on the others (opacity 0); the bar of the selected repo has no Start, Stop or Remove button. The command palette has Repo: Remove for a stopped repo. svelte-check and make test pass; README lint has 0 hard findings.
