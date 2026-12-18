---
id: F010
title: Secret store and grants with end times
status: planned
phase: P05
tags: [secrets, security]
decisions: [ADR-004]
files: []
---

## Goal
An encrypted store on the host holds named secrets. A grant gives one repo one secret until an end time. The daemon API and the CLI add, list, remove, grant and revoke, and every change goes to the audit log.

## Requirements
- XChaCha20-Poly1305 with a 32-byte master key file of mode 0600 in the config directory; the store file is 0600, written by temp file and rename; the name of a secret is the additional data.
- A name is 1 to 64 characters of A-Z, a-z, 0-9, dot, dash and underscore.
- A value comes from stdin or the request body, never from argv, a URL or a log. A list shows names, sizes and times, never values.
- Grant lifetimes as in egress: 5m, 15m, 1h, stop, permanent. Grants end on the timer, at container stop for stop, and when the secret is removed.
- Expired grants are gone at daemon start before any socket opens.
- Topics secrets and secrets.grants/ID for the UI.
- Tests: encrypt and decrypt round trip, a wrong key and a changed name fail, grant expiry with a fake clock, file modes.

## Acceptance
