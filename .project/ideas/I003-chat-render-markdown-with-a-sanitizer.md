---
id: I003
title: Chat: render Markdown with a sanitizer
status: open
tags: [web, ai, security]
promoted_to:
---

## Idea
The chat shows text and code fences only. The VS Code extension renders Markdown to HTML and sanitizes it. The output is untrusted (ADR-010), so Markdown needs a strict sanitizer: no raw HTML, no scripts, links with https only.

## Why
