---
id: F050
title: Workbench polish: composer, scrolling, session states, empty editor
status: done
phase:
tags: [web, ai]
decisions: []
files: [web/src/ChatView.svelte, web/src/Markdown.svelte, web/src/TermView.svelte, web/src/Editor.svelte, web/src/Workbench.svelte, web/src/app.css, web/src/lib/chat.ts, web/src/lib/sessions.ts, web/src/lib/layout.test.ts, README.md, CHANGELOG.md]
---

## Goal
Polish the workbench around the chat without a redesign: one composer box, scrolling that does not pull the reader, session tabs with real states, a calm empty editor, and clear marks for host and sandboxed execution.

## Requirements
- Composer: one bordered box, crimson focus border, icon send button, Stop while Claude works, mode, model, effort and attach in the toolbar, cache and send at the right, keys in the tooltip, narrow panels hide details first.
- Chat: prose at most 92ch, code and output at full width, stronger inline code, copy buttons on hover or focus.
- Scrolling: follow only at the end, Jump to latest, own scroll position per session, stable scrollbar gutter.
- Tabs: state dot only from the daemon (running, exit code, guest connection) and the chat stream (busy, open request, init); unread mark after the replay; rename by double-click or context menu; compact tabs.
- Empty editor: mascot, Open file, Search, Review changes with the count, Focus the agent, the real shortcuts.
- Host repos keep the amber Host · no sandbox mark; container repos get a neutral Container mark; the active layout button is marked.

## Acceptance
Checked in headless Firefox against a harness with scripted stream-json lines and against the running daemon (read-only): wide and narrow chats, long Markdown and code, three sessions with real states (working, ready, running) and the unread mark, streaming while reading (position kept, Jump to latest), question and permission cards, composer keys (Enter, Shift+Enter, Shift+Tab, Esc), the host and container marks, the empty editor actions, the tab context menu and compact tabs. vitest, svelte-check and biome pass.
