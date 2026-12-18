---
id: F049
title: Chat: Noir refinement with Markdown, tool rows and stats
status: done
phase:
tags: [web, ai, security]
decisions: [ADR-010, ADR-013]
files: [web/src/ChatView.svelte, web/src/QuestionCard.svelte, web/src/Markdown.svelte, web/src/CodeBlock.svelte, web/src/ToolRow.svelte, web/src/Workbench.svelte, web/src/app.css, web/src/lib/chat.ts, web/src/lib/chat.test.ts, web/src/lib/markdown.ts, web/src/lib/markdown.test.ts, README.md, docs/threat-model.md, CHANGELOG.md]
---

## Goal
The chat reads as a compact Noir conversation, not as a debug console: Markdown text, compact tool rows, one card per question, and short statistics under each turn, with all functions, permissions and security controls kept.

## Requirements
- Header: two lines with the mark of Claude in terracotta, version, model, effort and plan; the working directory in the tooltip.
- Markdown: headings, bold, lists, tables, inline code, code blocks with colors and Copy. No {@html}: raw HTML stays text, links https only, images load nothing.
- A file of the workspace in the text opens the editor tab at the line.
- Tool rows of about 26 px: icon, name, short command, state; expanded: arguments, output, time and exit code when Claude gives them. Success collapsed, failure open, runs of one tool grouped. Pending permissions stay visible.
- AskUserQuestion: one card, no raw tool row; Recommended mark; amber accent while open; collapses to question and answer and opens again.
- Stats under each turn: time, tokens in and out; tooltip with cache, cost and requests; only values of the result line.
- Semantic Noir tokens in app.css; typography and spacing as the brief.

## Acceptance
The chat renders Markdown without {@html} (raw HTML as text, https links only, no image loads), file names open the editor, tool rows group runs of one tool and keep failures open, AskUserQuestion shows one card that collapses to the answer, and each turn shows time and tokens with details in the tooltip (markdown.test.ts, chat.test.ts). vitest, svelte-check and biome pass.
