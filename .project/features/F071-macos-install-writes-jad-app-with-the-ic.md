---
id: F071
title: macOS install writes jad.app with the icon
status: done
phase:
tags: [macos, release]
decisions: []
files: [cmd/jad/macapp.go, cmd/jad/macapp_test.go, cmd/jad/launchd.go, cmd/jad/host.go, README.md, CHANGELOG.md]
---

## Goal
On macOS, jad install writes ~/Applications/jad.app with the icon of jad, so Spotlight and Launchpad start jad open.

## Requirements

## Acceptance
installMacApp writes Info.plist with CFBundleIconFile and LSUIElement, an executable script that runs jad open, and jad.icns with the 512 px PNG as ic09 (TestInstallMacApp, TestICNS). --desktop=false skips it. go vet passes for darwin/arm64. make test passes.
