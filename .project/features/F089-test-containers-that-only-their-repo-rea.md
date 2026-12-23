---
id: F089
title: Test containers that only their repo reaches
status: done
phase:
tags: [container, network, ssh]
decisions: [ADR-024, ADR-023]
files: [internal/registry/registry.go, internal/egress/manager.go, internal/egress/proxy.go, internal/daemon/tests.go, internal/daemon/tests_test.go, internal/daemon/daemon.go, internal/daemon/daemon_test.go, internal/daemon/api.go, cmd/jad/test.go, cmd/jad/main.go, assets/Containerfile, web/src/TestsPanel.svelte, web/src/RepoSettings.svelte, web/src/Workbench.svelte, web/src/lib/types.ts, web/src/lib/lib.test.ts, internal/itest/threat_test.go, README.md, CHANGELOG.md, docs/threat-model.md]
---

## Goal
A repo gets a time-limited second container as a target of a test deployment, which it reaches with ssh and chosen ports, and nothing else reaches.

## Requirements

## Acceptance
Unit test TestTestContainer: StartTest refuses a bad lifetime and port 22; it registers proj-test with TestOf and an end of 1 h, writes authorized_keys and the sshd configuration into the test container and the Host block, key and known_hosts into the repo; the route leads port 22 to sshd, refuses a port that is not linked, does nothing for another repo or a real host; Extend gives 4 h; End removes the entry, empties the ssh files and the route. make integration with real rootless podman and the rebuilt image: in the repo container, ssh repo-test echo via-ssh works with strict host key checking, curl http://repo-test:8080/ gives 200 from a python server in the test container, port 9090 is refused as not linked, the test container cannot reach its own name, and ssh fails after EndTest. make check passes.
