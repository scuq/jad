---
id: F106
title: The chat shows the output of a local command as a note
status: done
phase:
tags: [chat]
decisions: []
files: [web/src/lib/chat.ts, web/src/lib/chat.test.ts]
---

## Goal

## Requirements

## Acceptance
A /model switch shows the note 'Model: opus (claude-opus-5-5)' and sets the model of the chat. Output on stderr shows as an error note. The echo of the command and empty output show nothing. User text that only mentions the tag stays a user bubble. The tests in web/src/lib/chat.test.ts pass.
