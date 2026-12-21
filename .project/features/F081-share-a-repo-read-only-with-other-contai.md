---
id: F081
title: Share a repo read-only with other containers for a time
status: done
phase:
tags: [folders, web, security]
decisions: [ADR-022]
files: [internal/folder/, internal/daemon/folders.go, internal/daemon/api.go, internal/daemon/daemon_test.go, internal/itest/threat_test.go, cmd/jad/main.go, web/src/ShareRepo.svelte, web/src/lib/share.ts, web/src/lib/share.test.ts, web/src/Workbench.svelte, web/src/FoldersPanel.svelte, web/src/lib/types.ts, README.md, CHANGELOG.md]
---

## Goal
Let the agent of one repo read the code of another repo for a time, from the repo list, in one or both directions.

## Requirements

## Acceptance
The threat-model suite with real podman proves it: a container reads /folders/repo2/code.txt of another registered repo, a write there fails, the revoke removes the folder, and the daemon refuses a writable and a permanent grant of that repo. Unit tests cover CheckShare (another repo and a directory in it permitted; the own repo, a directory that holds a repo, and home refused), GrantShared and Extend (permanent refused, the shared mark stays), the daemon path with the fake mounter, and the share plan of the dialog for one and both directions. The API default of the lifetime is 1h. svelte-check, vitest, and the build pass. The Share dialog and the repo tag in the Folders view are not tried in a browser.
