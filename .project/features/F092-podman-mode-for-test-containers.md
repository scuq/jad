---
id: F092
title: Podman mode for test containers
status: done
phase:
tags: [podman, tests]
decisions: [ADR-026, ADR-024]
files: [assets/Containerfile, internal/podman/, internal/registry/registry.go, internal/daemon/tests.go, internal/daemon/tests_test.go, internal/daemon/spec.go, internal/daemon/api.go, internal/itest/threat_test.go, cmd/jad/test.go, cmd/jad/main.go, web/src/TestsPanel.svelte, web/src/lib/types.ts, internal/guest/jadskill/SKILL.md, README.md, CHANGELOG.md, docs/threat-model.md]
---

## Goal
podman 5 runs nested containers in a test container that the user starts with the podman mode, for a test deployment of a project.

## Requirements

## Acceptance
TestArgvNested: with Nested, argv adds --cap-add of the 10 capabilities and --device=/dev/fuse, keeps --cap-drop=ALL, no-new-privileges, keep-id, and --network=none, and has no SYS_ADMIN, NET_ADMIN, NET_RAW, or --privileged; without it, neither. TestPodmanMode: only a registry entry with TestOf and TestPodman gets Nested and the label io.jad.podman on. Threat suite with the trixie image: podman in the repo container fails with CapEff 0; a test container with the mode, through ssh, has capabilities without SYS_ADMIN, runs a nested container from an imported tar with podman 5.4.2, and a nested http.server on the linked port 8080 answers 200 to the repo. All 15 subtests pass, make check passes. Found and fixed: sshd refused the locked jad (password !) once DAC_OVERRIDE let it read /etc/shadow; jad now has *. Not checked: a pull from a registry through the egress proxy, and RHEL 9.
