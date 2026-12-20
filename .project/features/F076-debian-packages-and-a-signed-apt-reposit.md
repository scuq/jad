---
id: F076
title: Debian packages and a signed apt repository on GitHub Pages
status: done
phase:
tags: [release, packaging]
decisions: [ADR-020]
files: [packaging/, .github/workflows/pages.yml, .github/workflows/ci.yml, cmd/jad/gatewayinstall.go, cmd/jad/gatewayinstall_test.go, README.md, CHANGELOG.md]
---

## Goal
apt install jad works on Debian and Ubuntu from a signed repository on GitHub Pages, which each release updates.

## Requirements

## Acceptance
pages.yml (run by hand) built jad_0.3.0_amd64.deb and jad_0.3.0_arm64.deb from the v0.3.0 binaries after the SHA256SUMS check, signed the repository with the key in APT_SIGNING_KEY (fingerprint 6FFA71EFF8CEB5C5D88147E9175AD59699150889, equal to packaging/apt/jad.asc), and deployed https://scuq.github.io/jad/. The commands of the page install jad v0.3.0 to /usr/bin/jad on clean Debian trixie and Ubuntu 24.04 containers. A tampered InRelease fails the signature check. CI builds and installs the package from each build. jad gateway install uses /usr/bin/jad in the units when it runs from there (unit test).
