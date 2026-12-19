---
id: F056
title: macOS port: host repos, launchd, Keychain
status: done
phase:
tags: [build, release, install]
decisions: [ADR-015]
files: [install.sh, Makefile, .github/workflows/release.yml, .github/workflows/ci.yml, go.mod, cmd/jad/host.go, cmd/jad/launchd.go, cmd/jad/launchd_test.go, cmd/jad/daemon.go, cmd/jad/open.go, cmd/jad/main.go, internal/peercred/, internal/paths/, internal/podman/none.go, internal/daemon/launchd.go, internal/daemon/launchd_test.go, internal/daemon/hostrunner_linux.go, internal/daemon/hostrunner_darwin.go, internal/daemon/host_test.go, internal/daemon/daemon.go, internal/daemon/api.go, internal/guest/hostpath.go, internal/guestbin/, README.md, docs/, CHANGELOG.md, .gitlab-ci.yml]
---

## Goal
jad installs and runs on macOS with host repos (ADR-015): the curl installer, a LaunchAgent, launchd jobs for host repos, the trust of the local CA in the keychain, and jad open.

## Requirements

## Acceptance
GOOS=darwin builds jad and the guest as Mach-O without cgo, and make test vets darwin/arm64. peercred reads LOCAL_PEERPID and xucred on darwin. The darwin daemon uses podman.None and Launchd: a container repo add fails with ErrNoContainers (TestHostOnly), and the launchd runner starts, reads, stops and lists jobs io.jad.host-ID (TestLaunchd*). jad install on darwin writes the LaunchAgent io.jad.daemon, trusts the CA in the login keychain, and bootstraps the agent. install.sh installs jad-darwin-ARCH with shasum. The release builds jad-darwin-amd64 and jad-darwin-arm64. Not run on a real Mac.
