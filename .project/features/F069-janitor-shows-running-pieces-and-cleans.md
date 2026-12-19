---
id: F069
title: Janitor shows running pieces and cleans caches and leftovers
status: done
phase: P07
tags: [state, web, podman]
decisions: [ADR-017]
files: [internal/janitor/, internal/podman/store.go, internal/podman/fake.go, internal/daemon/janitor.go, internal/daemon/janitor_test.go, internal/daemon/api.go, internal/daemon/daemon.go, cmd/jad/janitor.go, cmd/jad/main.go, cmd/jad/host.go, web/src/HousekeepingPanel.svelte, web/src/lib/janitor.ts, web/src/lib/janitor.test.ts, web/src/Workbench.svelte, README.md, CHANGELOG.md]
---

## Goal
The user sees which pieces of jad run (daemon, proxy, containers, unknown jad processes) and which caches and leftovers use space, and removes them from the command line or the web.

## Requirements
- jad janitor [--json] [--days N] reports; jad janitor clean [--safe] [--days N] [--yes] [ID...] removes.
- Items: dangling and aditor images, exited containers of removed repos, orphan and aditor home volumes, orphan repo state, tool caches and old Claude data in home volumes, build outputs in checkouts.
- Rules of ADR-017.
- GET /v1/janitor and POST /v1/janitor/clean; a Housekeeping panel in the web.
- jad doctor warns above 5 GB to reclaim.

## Acceptance
Scan finds dangling and aditor images, orphan containers, volumes and state, old guest binaries, tool caches, old Claude data and build outputs; nested repos give one build item (TestScan). A safe clean removes only safe items, makes read-only module dirs writable first, keeps new transcripts (TestCleanSafe). Items of a running repo stay (TestCleanSkipsRunning, TestJanitor); unsafe items go only by ID (TestCleanByID); host repo data is report only (TestHostRepoReportOnly). Unknown jad processes are classified (TestClassify). GET /v1/janitor and POST /v1/janitor/clean answer, each removal goes to the audit log (TestJanitor). Web helpers pass janitor.test.ts. A read-only scan against real podman took 0.9 s. make check passes.
