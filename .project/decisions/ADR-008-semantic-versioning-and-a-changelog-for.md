---
id: ADR-008
title: Semantic versioning and a changelog for each release
status: accepted
date: 2026-12-18
tags: [release]
superseded_by:
files: []
---

## Context
aditor now ships release binaries through a curl installer (ADR-007). Users upgrade by running the installer again, so they need to know from a version number whether an upgrade breaks something, and what changed.

## Decision
- Versions follow Semantic Versioning 2.0.0. A release is a git tag vMAJOR.MINOR.PATCH, optionally with a pre-release suffix such as v0.2.0-rc.1, which GitHub marks as a pre-release.
- Before 1.0.0, a MINOR bump may break the CLI, the state files or the guest protocol; a PATCH bump never does. From 1.0.0 on, only a MAJOR bump breaks them.
- CHANGELOG.md follows Keep a Changelog 1.1.0. Before each release, the section ## [X.Y.Z] - DATE lists the user-visible changes under Added, Changed, Deprecated, Removed, Fixed and Security, and the compare links at the end name the new tag.
- The release workflow refuses a tag that is not semver or has no non-empty section in CHANGELOG.md, and uses that section as the release notes (.github/changelog.sh).

## Consequences
A release needs a commit with the changelog section before the tag. A breaking change must say so in the changelog under Changed or Removed. GitHub no longer generates release notes from commits.
