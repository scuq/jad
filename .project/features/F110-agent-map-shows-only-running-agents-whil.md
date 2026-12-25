---
id: F110
title: Agent map shows only running agents while it opens by itself
status: done
phase:
tags: [web, chat]
decisions: []
files: [web/src/ChatView.svelte, README.md, CHANGELOG.md]
---

## Goal
With many agents, the agent map takes little space: opened by itself it lists only the running agents, finished agents go away, and the user can hide it.

## Requirements

## Acceptance
Opened by itself while agents run, the agent map lists only the running agents; a finished agent leaves the list and the map closes when none runs. Show all lists all agents, Running only goes back, the x hides the map until the running count grows. The header row is sticky. The agents buttons open all agents or hide the map. svelte-check 0 errors, make check passes. Not checked in a browser.
