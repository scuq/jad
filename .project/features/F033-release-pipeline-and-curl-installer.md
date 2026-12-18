---
id: F033
title: Release pipeline and curl installer
status: done
phase:
tags: [release]
decisions: [ADR-007]
files: [.github/workflows/, install.sh, Makefile, cmd/aditor/host.go, cmd/aditor/image.go, cmd/aditor/image_test.go, cmd/aditor/main.go, internal/podman/cli.go, internal/web/server_test.go, README.md, docs/operator.md]
---

## Goal
A fresh machine installs or upgrades aditor with one curl command, from a release binary that GitHub Actions builds.

## Requirements
- release.yml builds amd64 and arm64 in debian:bullseye on a v* tag, checks the links and the glibc symbols, and publishes the binaries, install.sh and SHA256SUMS. ci.yml runs make check on pushes and pull requests.
- install.sh checks the host tools, verifies the checksum, installs to PREFIX/bin with a rename, and runs aditor install --now.
- aditor install turns on linger, builds the image when it is missing or of another recipe (--image auto|always|never), enables and restarts the unit with --now, and runs doctor. doctor warns about an image of another recipe.

## Acceptance
install.sh against a local server with stub podman, systemctl and loginctl downloads the binary, verifies SHA256SUMS, installs to PREFIX/bin, and aditor install writes the unit, turns on linger, builds the missing image, enables and restarts the unit and runs doctor; a wrong checksum stops the script. Unit tests cover --image auto|always|never. make test passes without podman (web tests use the fake mounter). The release and ci workflows run on GitHub at the first push and tag.
