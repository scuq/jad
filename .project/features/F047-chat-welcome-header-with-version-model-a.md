---
id: F047
title: Chat: welcome header with version, model and plan
status: done
phase:
tags: [web, ai, guest]
decisions: []
files: [internal/proto/proto.go, internal/guest/chat.go, internal/guest/chat_test.go, web/src/lib/chat.ts, web/src/lib/chat.test.ts, web/src/ChatView.svelte, CHANGELOG.md]
---

## Goal
A chat starts with a header as the TUI of Claude Code shows it: the version of Claude Code, the model with its effort, the plan of the account, and the working directory.

## Requirements
- The guest keeps claude_code_version and account.subscriptionType of the answer to initialize, cut to chatStrMax, and sends them in jad_state as version and plan, and in GET .../chat.
- The web keeps version and plan from jad_state, and the cwd and claude_code_version from system/init.
- The top of the chat log shows Claude Code vVERSION, then the model name with the effort and the plan, then the cwd; a value that is not known is left out.
- The guest sends no email and no organization of the account.

## Acceptance
The guest keeps claude_code_version and account.subscriptionType of initialize and sends them as version and plan in jad_state, without email or organization (TestChatInitAndSettings, TestChatSpinnerVerbs). The web takes version and plan from jad_state and cwd from system/init, and the chat log starts with Claude Code vVERSION, the model with its effort and the plan, and the cwd (chat.test.ts: chat header). make test, vitest, svelte-check and biome pass.
