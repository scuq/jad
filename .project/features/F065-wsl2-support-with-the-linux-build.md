---
id: F065
title: WSL2 support with the Linux build
status: done
phase:
tags: [build, release]
decisions: []
files: [internal/paths/wsl.go, internal/paths/wsl_test.go, cmd/jad/open.go, cmd/jad/open_test.go, cmd/jad/trust.go, cmd/jad/host.go, install.sh, README.md, docs/operator.md, CHANGELOG.md]
---

## Goal
Run the Linux release on WSL2. jad open starts the Windows browser, jad install trusts the local CA in the Windows store of the user, and install.sh and jad doctor find a WSL without systemd. No Windows binary: jad needs podman, systemd, and PAM.

## Requirements

## Acceptance
make test passes with unit tests for IsWSL and wslBrowser. On WSL2: install.sh stops without systemd and prints the wsl.conf fix; jad install trusts the CA in the Windows user root store with certutil.exe; jad open starts the Windows default browser through wslview or explorer.exe; jad doctor shows wsl systemd and tls windows. README, operator guide and CHANGELOG describe WSL2. Not yet tried on a real Windows host.
