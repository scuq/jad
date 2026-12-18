---
id: F011
title: Secret delivery through req.sock: creds and request
status: planned
phase: P05
tags: [secrets, guest]
decisions: [ADR-004]
files: []
---

## Goal
A process in the container reads a secret with creds get NAME only while a grant is in force for its repo, and asks for one with request secret NAME, which waits up to 30 seconds for an answer in the UI.

## Requirements
- One req.sock in each instance directory, the read-only mount at /run/aditor.
- creds get writes the value to stdout and nothing else; exit status 1 and a short reason when there is no grant.
- request secret NAME holds like an egress request; allow gives a grant with a lifetime, deny or no answer refuses.
- Every read and every answer goes to the audit log without the value.
- Topic secrets.requests for the UI.

## Acceptance
