---
id: F072
title: Electron desktop app for Linux and macOS
status: done
phase:
tags: [release, web, macos]
decisions: [ADR-018]
files: [desktop/, cmd/jad/open.go, cmd/jad/desktop.go, cmd/jad/macapp.go, cmd/jad/macapp_test.go, install.sh, .github/workflows/desktop.yml, .github/workflows/release.yml, .github/workflows/ci.yml, README.md, CHANGELOG.md]
---

## Goal
Linux and macOS users open jad in a desktop app with the jad icon, without Chrome and without a trusted CA in the system store.

## Requirements

## Acceptance
desktop/ is an Electron shell: it runs jad open --json, accepts a certificate of 127.0.0.1 or localhost only if the jad CA signed it (node --test desktop/test: 4 pass), and opens other sites in the default browser. A local Linux arm64 build loaded the workbench from the running daemon, with the ticket redeemed. jad open starts the app if it is installed (TestDesktopCommandLinux); jad install keeps the Electron jad.app on macOS (TestInstallMacAppKeepsDesktopApp). install.sh installs the app from a local fake release. The desktop workflow builds the Linux tar.gz and the ad-hoc signed macOS zip; the release calls it. make test passes.
