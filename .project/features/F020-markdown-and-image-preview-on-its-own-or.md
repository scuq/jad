---
id: F020
title: Markdown and image preview on its own origin
status: planned
phase: P07
tags: [web, security, preview]
decisions: []
files: []
---

## Goal
Show a Markdown file as HTML and an image of a repo, never in the origin of the workbench.

## Requirements
- A second TLS listener on the port after the UI port serves only previews, with a capability token for each repo and an end time.
- Markdown renders without raw HTML; each answer has a sandbox CSP with no script.
- The guest reads the bytes of an image up to 512 KiB; the editor shows the preview beside the tab.

## Acceptance
