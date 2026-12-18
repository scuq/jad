---
id: ADR-007
title: Release: portable glibc build, curl installer, image overlay
status: accepted
date: 2026-12-18
tags: [release, image]
superseded_by:
files: []
---

## Context
A fresh machine needed Go, Node, gcc, libpam headers and a clone to get aditor. Users want a curl install of a release binary, and extra tools in the image without a fork of the recipe. A static musl binary cannot use the host PAM: libpam dlopens glibc modules (ADR-005).

## Decision
- GitHub Actions builds the release on a v* tag for amd64 and arm64 with cgo in a debian:bullseye container (glibc 2.31), with Go from go.mod through setup-go and Node 22. The binary links only libc and libpam.so.0 (plus libpthread and libdl of glibc 2.31) and no glibc symbol newer than 2.31; a CI step checks both.
- The release holds aditor-linux-amd64, aditor-linux-arm64, SHA256SUMS and install.sh. install.sh downloads and verifies the binary into ~/.local/bin and runs aditor install --now, which sets up the unit, linger and the image, restarts the daemon and runs doctor.
- The embedded recipe builds localhost/aditor-base:latest. An optional ~/.config/aditor/image/Containerfile builds localhost/aditor:latest on top of it with --build-arg BASE; its first FROM must name the base. Without it the base is tagged as localhost/aditor:latest.

## Consequences
No musl or non-systemd host is a target. A host with glibc older than 2.31 must build from source. An overlay cannot replace the base, so the guest, the user and the hardening of the base stay. An upgrade with a new recipe rebuilds the base, and the overlay runs again on top. The overlay directory is below ~/.config/aditor, which a folder grant never reaches.
