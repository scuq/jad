---
id: ADR-013
title: Chat answers AskUserQuestion with the picks of the user
status: accepted
date: 2026-12-18
tags: [ai, guest, security]
superseded_by:
files: []
---

## Context
ADR-010 lets an allow answer only with the input that Claude asked for. AskUserQuestion takes the answers of the user in its input, in the key answers: question text -> answer. Without it, an Allow gives Claude no answers, and Claude goes on as if the user did not answer.

## Decision
The perm command takes answers, a map of question text to answer. The guest adds them as the key answers to the input of the open request, only when that request is for AskUserQuestion, and refuses answers for each other tool. At most 16 answers, each question and answer at most 4096 bytes. A bad command leaves the request open. The web picks the labels of the options, joins the labels of a multiple choice with ', ' and adds the own text of the user last. Skip is a deny with a message for Claude.

## Consequences
The guest changes one key of the input of one tool; each other allow stays the input that Claude asked for. The field answers is optional: a guest without it ignores it and answers as before, so the guest protocol version stays. A change of the answers shape in Claude Code breaks the card.
