---
id: ADR-004
title: Secrets stay on the host until a grant
status: superseded
date: 2026-12-18
tags: [secrets, security]
superseded_by: ADR-006
files: []
---

## Context
aibox mounts the ciphertext of all secrets into every container and exposes a key for a grant. All containers share one writable assistant config volume with the login, so one repo can plant settings or hooks that run in the others.

## Decision
The store is on the host, XChaCha20-Poly1305 with a master key file of mode 0600. creds in the container asks req.sock, and the daemon answers with the value only while a grant for that repo and that secret is in force. The AI login is a secret: a claude setup-token token or an API key, put in the environment of the agent session only. Each repo has its own config volume.

## Consequences
No ciphertext and no key in a container. Repos are isolated from each other. A secret that an agent read stays known to it: the UI says so. Codex needs an API key or one login per repo.
