---
id: F044
title: Host repos: edit and run a repo directly on the host
status: done
phase:
tags: [guest, web, security]
decisions: [ADR-014]
files: [internal/registry/, internal/guest/guest.go, internal/guest/home.go, internal/guest/hostpath.go, cmd/jad-guest/main.go, internal/daemon/host.go, internal/daemon/host_test.go, internal/daemon/daemon.go, internal/daemon/api.go, internal/daemon/login.go, internal/daemon/loginrun.go, internal/daemon/folders.go, internal/daemon/term.go, cmd/jad/client.go, cmd/jad/main.go, web/src/AddRepo.svelte, web/src/Workbench.svelte, web/src/lib/types.ts, README.md, docs/architecture.md, docs/threat-model.md, CHANGELOG.md]
---

## Goal
Add a repo that jad edits and runs directly on the host, without a container (ADR-014).

## Requirements
- jad add --host DIR and a checkbox with a warning in the Add a repo dialog; the runtime is fixed after the add.
- start runs jad-guest run-host in the systemd user unit jad-host-ID; stop stops the unit and its processes; the unit runs on through a daemon restart.
- ctl.sock accepts only the main process of the unit.
- Sessions start in the repo, with the real HOME, the PATH of a login shell, and creds and request first in PATH.
- No stored login, no home writes, no folder grants, no login run, no egress proxy, no volumes for a host repo.
- The workbench marks a host repo in the list and the bar, and the Network, Folders and Settings views say what does not apply.

## Acceptance
jad add --host and the dialog checkbox add a host repo; start runs jad-guest run-host as jad-host-ID under systemd, the guest connects, and after a daemon restart it connects again; a shell session starts in the repo with the login PATH, creds first and JAD_RUN_DIR set; creds answers through req.sock; stop ends the unit and its processes and rm --volumes removes no volume (manual run on the host, TestHostRepo, TestHostRepoReconcile). A host repo gets no stored login, no folder grant and no login run, and its guest refuses home reads and writes (TestHostRepo). The workbench marks host repos. make test, biome, svelte-check and vitest pass.
