---
id: F007
title: Workbench shell: project rail and terminal panes
status: done
phase: P04
tags: [web, terminal]
decisions: [ADR-002, ADR-005]
files: [web/src/, web/package.json, web/package-lock.json, web/vite.config.ts, README.md]
---

## Goal
The browser shows the workbench shell in Noir: a project rail with all repos and their state, and for the selected repo a tab bar of terminal sessions with xterm.js over /ws/term. A new session of kind shell, claude or codex starts from the tab bar. A switch between repos keeps the terminals of the other repos alive in memory, so the switch is a DOM swap.

## Requirements
- xterm.js with the fit and WebGL addons, bundled, no CDN. Colors come from the Noir tokens.
- One /ws/term socket for each tab, one channel for each open terminal. Handle attached, reset (clear, then the buffer), exit and error. Reconnect with backoff and attach again.
- Resize on fit, sent as op resize.
- The rail subscribes to repos; the tab bar subscribes to sessions/ID.
- The status bar shows the socket state in text and color (scuq-hmi-semantics).
- Start and stop of a repo from the rail, with a confirmation for stop.
- No repo content renders as HTML.
- vitest for the channel protocol code; svelte-check and biome clean.

## Acceptance
The page shows a Noir shell: a rail with all repos and their state in text and color, a bar with Start or Stop (Stop asks for a confirmation that names the repo and what ends), session tabs with exit codes, New session for shell, claude, or codex, and a status bar with the state of both sockets. Terminals are xterm.js 6 with the fit and WebGL addons, bundled, one /ws/term socket for each tab and one channel for each terminal, with reconnect, attach again, reset, exit, error, and resize. Terminals of other repos and tabs stay mounted and hidden, so a switch keeps screen and scrollback. A ticket in a new hash on an open tab logs in. vitest covers frames, onBinary bytes, and dispatch. svelte-check, biome, and make test pass. End to end in headless Firefox on podman: ticket login, a shell started from the UI in each of two repos, typed commands ran in each container (repo-a-42, repo-b-55), A kept its output after the switch to B and back, WebGL drew. After a daemon restart the page showed the login, and a new ticket showed the session of A with its output replayed. The stop dialog showed, and Escape cancelled it.
