---
id: F011
title: Secret delivery through req.sock: creds and request
status: done
phase: P05
tags: [secrets, guest]
decisions: [ADR-004]
files: [internal/secret/, internal/proto/proto.go, internal/guest/, cmd/aditor-guest/main.go, internal/daemon/, cmd/aditor/, README.md]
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
Tests: get works only with a grant of the same repo; a missing name gives the same answer as no grant; a request with no answer is refused at the deadline, allow returns and adds a grant with source request, deny refuses, and the same request is refused at once for a minute; a bad name is refused. In a real container: creds get exits 1 without a grant, request secret waits and returns after secret answer allow, creds get then prints the value, revoke ends the next read, deny refuses, and a grant to another repo does not help. The value is in no audit line or journal line. make test passes.
