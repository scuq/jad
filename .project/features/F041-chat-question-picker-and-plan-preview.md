---
id: F041
title: Chat: question picker and plan preview
status: done
phase:
tags: [web, ai, guest]
decisions: [ADR-010, ADR-013]
files: [internal/guest/chat.go, internal/guest/chat_test.go, internal/proto/proto.go, internal/daemon/api.go, internal/daemon/term.go, internal/preview/, web/src/ChatView.svelte, web/src/QuestionCard.svelte, web/src/PlanPreview.svelte, web/src/lib/chat.ts, web/src/lib/chat.test.ts, web/src/lib/preview.ts, README.md, docs/threat-model.md, CHANGELOG.md]
---

## Goal
AskUserQuestion shows a card with the options to pick, and Claude gets the answers. A plan opens in a temporary Markdown preview.

## Requirements
- AskUserQuestion: a card with header, question, options with description, multiple choice, Other with own text, the preview of an option, Answer and Skip.
- The guest adds answers only to an open AskUserQuestion request (ADR-013).
- Plan: Open preview renders the plan as Markdown on the preview origin, in a dialog with Approve plan and Keep planning while the request is open.
- The daemon keeps a preview text in memory only: at most 16 texts of 256 KiB, one hour each.

## Acceptance
AskUserQuestion shows a card with the options, multiple choice, Other and option previews; Answer sends the answers and the guest adds them as answers to the input of that request only (TestChatAnswers), and a bad answer leaves the request open. Skip denies with a message. A plan has Open preview: the daemon keeps the text for an hour (at most 16 texts of 256 KiB) and the preview origin renders it with the sandbox CSP (TestPreviewDoc). make test, biome, svelte-check and vitest pass.
