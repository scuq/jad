---
id: F040
title: Rename project to jad
status: done
phase:
tags: [build, release]
decisions: [ADR-012]
files: [go.mod, Makefile, install.sh, .gitignore, .github/workflows/release.yml, assets/Containerfile, cmd/jad/, cmd/jad-guest/, internal/, web/, README.md, docs/, CHANGELOG.md, CLAUDE.md]
---

## Goal
Rename the project from aditor to jad in all source, docs and build files, with a one-time move of the state of an aditor install (ADR-012).

## Requirements

## Acceptance
Commit a2e7d25 renames all names in the source to jad (ADR-012). The name aditor stays only in the migration code that ADR-012 names: internal/paths/legacy.go, internal/daemon/legacy.go, internal/secret/legacy.go, web/src/lib/legacy.ts, cmd/jad/host.go and cmd/jad/daemon.go.
