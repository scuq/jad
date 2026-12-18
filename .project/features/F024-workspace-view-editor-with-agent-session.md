---
id: F024
title: Workspace view: editor with agent sessions panel
status: done
phase: P07
tags: [web, editor, terminal]
decisions: []
files: [web/src/Workbench.svelte, web/src/TermView.svelte, web/src/Editor.svelte]
---

## Goal
The default view shows the file tree and the editor, with the agent sessions of the repo in a resizable panel at the right, as in an IDE with a chat panel.

## Requirements
- A Workspace view, the default, keeps the last view in localStorage.
- The right panel has one tab for each session and + claude, + codex, + shell buttons.
- A splitter sets the panel width, at least 280 px for each side, kept in localStorage.
- Ctrl-P and Ctrl-Shift-F go to the editor only when the focus is not in the panel.
- The Terminals and Editor views stay.

## Acceptance
The default Workspace view shows the tree and editor with the sessions panel at the right, checked in Firefox on the ping repo: the README opened beside the claude session, + shell, + claude and + codex buttons show, the panel stays at most half the width, and Ctrl-P in a session goes to the session. Containers and sessions survived two daemon restarts.
