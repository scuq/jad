---
id: ADR-024
title: Test containers that only their repo reaches, through ssh and linked ports
status: accepted
date: 2026-12-23
tags: []
superseded_by:
files: [internal/daemon/tests.go, internal/egress/proxy.go, internal/registry/registry.go, assets/Containerfile]
---

## Context
A repo needs a target for a test deployment, as a server to ssh into. Podman in the repo container needs the capabilities SETUID, SETGID, SYS_CHROOT, DAC_OVERRIDE and more as ambient capabilities of the agent, and /dev/fuse: a spike showed that it works with no-new-privileges, but each agent process then holds these capabilities. The containers have no network, so two containers cannot reach each other directly.

## Decision
The daemon starts a test container NAME-test of a repo: a registry entry with TestOf, Until, and TestPorts, the image of the repo, the same hardening, no host skills, no agent login, and an empty work directory below the state directory. It always has an end: 15m, 1h, 4h, or 8h, and Extend. The egress proxy of the repo routes the name NAME-test (also NAME-test.jad) before any rule: port 22 to sshd on 127.0.0.1:2222 in the test container (the user cannot bind 22), each TestPort to the same port, and each other port is refused. Only the repo of TestOf gets the route. The connection goes through port.dial of the guest of the test container (ADR-023). sshd runs as the user, as a session, with a host key and a client key that the daemon makes with Ed25519 and keeps in the state of the test container. The daemon writes ~/.ssh/jad/NAME-test.conf, .key and .known_hosts into the home of the repo, and the image includes /home/jad/.ssh/jad/*.conf in the ssh configuration, so 'ssh NAME-test' works with strict host key checking. At the end, the daemon stops the container, removes it with its volume and directory, and empties the ssh files of the repo. A removed repo ends its test containers.

## Consequences
No repo container gets a capability or a device. The agent of the repo holds a key that opens only its own test container, and only while it exists. The test container has its own egress rules, as a repo. A repo whose container started from an image before this recipe has no include of the ssh files: rebuild the image and restart. Port 22 of the test container itself is not reachable, only 2222. The routed connections show in the connection log of the repo with the rule test-container.
