---
id: F042
title: Read secrets that aditor sealed
status: done
phase:
tags: [release, security]
decisions: [ADR-012]
files: [internal/secret/legacy.go, internal/secret/secret.go, internal/secret/secret_test.go, CHANGELOG.md]
---

## Goal
jad reads the secrets that aditor sealed: the rename of ADR-012 changed the aad prefix from aditor/secret/v1 to jad/secret/v1, so the daemon refused to start after an update from aditor.

## Requirements

## Acceptance
A store that aditor sealed opens: the daemon decrypts each entry with the aditor aad, seals it again under the jad aad with a new nonce, saves the store and records secret.reseal; a second start reseals nothing (TestResealAditor). A wrong key still stops the daemon (TestWrongKeyAndChangedName).
