---
id: ADR-014
title: Host repos run without a container
status: accepted
date: 2026-12-18
tags: [security, guest]
superseded_by:
files: []
---

## Context
Each repo runs in a rootless container with no network, its own home volume, and the daemon proxy as the only way out (ADR-001, ADR-003). Some repos need the tools, the files, the network, and the agent logins of the host itself, and the user wants to edit them in jad without a container.

## Decision
A repo has a runtime: container (the default) or host, chosen at add and fixed after. A host repo runs jad-guest as the user, in the systemd user unit jad-host-ID, with the repo directory as the work directory and the sockets in $XDG_RUNTIME_DIR/jad/i/ID. The daemon accepts ctl.sock only from the main process of that unit. Sessions get the PATH of a login shell of the user, the real HOME, and the own logins of the host: the daemon gives a host repo no stored login and writes no file into the home directory, and the guest refuses a home write in host mode. A host repo has no egress proxy, no network rules, no folder grants, no host skills mount, no git mode mounts, and no home volume. creds and request still work through req.sock. The web interface marks a host repo as not sandboxed, and the add asks for a confirmation.

## Consequences
A host repo has no boundary: an agent, a git hook, a build or a language server in it runs with all rights of the user, on the files and the network of the host. Only the audit log and the web login stand between the browser and a shell of the user. The threat model names it. The daemon code branches on the runtime in start, stop, status, reconcile, the handshake, sessions and logins.
