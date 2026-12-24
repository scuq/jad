---
id: ADR-026
title: Podman mode for test containers
status: accepted
date: 2026-12-24
tags: [podman, security, tests]
superseded_by:
files: []
---

## Context
Projects need a test deployment with containers. Rootless podman in a container needs capabilities that --cap-drop=ALL removes: a measured smallest set is CHOWN, DAC_OVERRIDE, FOWNER, FSETID, KILL, SETFCAP, SETGID, SETPCAP, SETUID, and SYS_CHROOT, plus /dev/fuse. With no-new-privileges, the setuid newuidmap does not work, so the capabilities must be in the ambient set of each process of the user. That gives them to the agent too, so the repo containers stay without them. Debian bookworm has podman 4.3, and projects ask for podman 5.

## Decision
- A test container started with the podman mode (TestPodman in the registry, --podman, the Podman inside checkbox) runs with --cap-add of those 10 capabilities and --device=/dev/fuse. All other options stay: --cap-drop=ALL first, no-new-privileges, the keep-id user namespace, --network=none, and the pids limit. The label io.jad.podman shows the mode.
- No repo container gets the mode. A registry entry without TestOf never gets it.
- The base image moves to Debian trixie, for podman 5.4, and has podman, crun, fuse-overlayfs, and uidmap. /etc/subuid and /etc/subgid give jad the IDs 1-999 and 1001-65535 of the container. containers.conf sets netns host, cgroups disabled, cgroupfs, file events, and the volume /proc:/proc, because the container has no network, no cgroup of its own, and refuses a fresh /proc mount.
- Image pulls use the egress proxy with the rules of the test container. Nested containers share the network of the test container, so the linked ports reach them.

## Consequences
The agent of the repo reaches the 10 capabilities through ssh, in the user namespace of the test container only. They give no right on the host, but they open more kernel code (mount, overlay, nested user namespaces) to the agent. A kernel bug in that code is the new risk. podman is in each container, and fails without the mode. Each image tool in the base must work on trixie.
