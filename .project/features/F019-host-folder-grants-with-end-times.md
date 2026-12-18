---
id: F019
title: Host folder grants with end times
status: done
phase: P07
tags: [folders, security, web]
decisions: []
files: [internal/folder/, internal/paths/paths.go, internal/podman/spec.go, internal/daemon/folders.go, internal/daemon/daemon.go, internal/daemon/spec.go, internal/daemon/api.go, internal/daemon/topics.go, internal/daemon/daemon_test.go, cmd/aditor/folder.go, cmd/aditor/main.go, web/src/FoldersPanel.svelte, web/src/AddRepo.svelte, web/src/Workbench.svelte, web/src/lib/types.ts, README.md]
---

## Goal
Give a repo a host folder below the home directory, read-only or read-write, for a lifetime, without a restart of the container.

## Requirements
- The folder shows at /folders/NAME through a shared mount under podman unshare (docs/spikes.md); expiry and revoke unmount it.
- Lifetimes as for egress rules; grants persist on the host; stop grants end with the container.
- Refuse a folder outside the home directory, the config and state directories of aditor, and a folder that holds the repo.
- CLI aditor folder ls|grant|revoke|extend, API and a Folders view; the audit log records each grant and revoke.

## Acceptance
Folder grants mount a host directory at /folders/NAME through podman unshare into a shared mount that the container mounts read-only with rslave; a grant reaches a running container at once. Read-only is set with mount --bind -o ro before the mount attaches (a spike showed that a remount does not reach the container), and Sync checks the flag and ends the grant if the mount is writable. Check refuses paths not strictly below home, the repos, ~/.ssh and the other denied directories, the aditor directories, and any directory that holds one, after resolving symlinks. Lifetimes 5m/15m/1h/stop/permanent with timers; grants persist in folder-grants.json; the audit log records grant, refusal, revoke and expire. Tests: TestCheck, TestNameAndGrant, TestExpiry (synctest), TestSync (fake mounter), TestFolderGrants (daemon). On a real container: ro grant readable and not writable, regrant --write writable, six refused paths, grant survives a daemon restart, revoke removes it, a stop grant ends at stop. Browser: Folders view, folder dialog grant, refusal in the dialog, revoke, no CSP violation. make test passes.
