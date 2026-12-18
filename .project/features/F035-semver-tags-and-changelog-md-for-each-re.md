---
id: F035
title: Semver tags and CHANGELOG.md for each release
status: done
phase:
tags: [release]
decisions: [ADR-008]
files: [CHANGELOG.md, .github/changelog.sh, .github/workflows/release.yml, docs/operator.md, README.md, CLAUDE.md]
---

## Goal
Each release has a semver tag and a section in CHANGELOG.md that becomes its release notes, starting with v0.1.0.

## Requirements
- CHANGELOG.md in Keep a Changelog format with an Unreleased section and the section of 0.1.0.
- .github/changelog.sh VERSION prints the section of VERSION and fails for a tag that is not semver or a missing or empty section.
- release.yml runs it first, and passes the section as --notes-file; a tag with a pre-release suffix becomes a pre-release.
- docs/operator.md describes the release steps; CLAUDE.md has the rule.

## Acceptance
changelog.sh v0.1.0 prints the 0.1.0 section of CHANGELOG.md; it fails for v0.2.0 (no section), an empty section, 0.1.0, v01.0.0 and v0.1.0+b1, and v1.2.3-rc.1 needs its own section. release.yml runs it in a notes job before the build, publishes the section with --notes-file, and marks a tag with a suffix as a pre-release. docs/operator.md has the release steps, CLAUDE.md the rule, README links the changelog.
