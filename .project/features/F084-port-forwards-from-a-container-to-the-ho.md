---
id: F084
title: Port forwards from a container to the host and the gateway
status: done
phase:
tags: [network, gateway, web]
decisions: [ADR-023, ADR-019]
files: [internal/proto/proto.go, internal/guest/ports.go, internal/guest/ports_test.go, internal/guest/guest.go, internal/daemon/ports.go, internal/daemon/ports_test.go, internal/daemon/daemon.go, internal/daemon/api.go, internal/daemon/topics.go, internal/web/forward.go, internal/web/forward_test.go, internal/web/gateway.go, cmd/jad/port.go, cmd/jad/main.go, cmd/jad/daemon.go, cmd/jad/gateway.go, web/src/PortsPanel.svelte, web/src/lib/ports.ts, web/src/lib/ports.test.ts, web/src/Workbench.svelte, internal/itest/threat_test.go, README.md, CHANGELOG.md, docs/threat-model.md]
---

## Goal
A dev server in a repo container, as on 127.0.0.1:18080, opens on the host and through the gateway with one click, as in VS Code.

## Requirements

## Acceptance
The guest reports the listening ports of the container (TestListening with a fake /proc, and in make integration a python3 http.server on 127.0.0.1:18080 shows within 2 s). Forward on 127.0.0.1 of the host works through fwd.sock, takes a free port if the port is in use, and ends with RemoveForward and Stop (TestPortForward, and in make integration against real rootless podman). A process in the container gets no answer on fwd.sock. ForwardHandler sends Host localhost:PORT, keeps app cookies, turns a redirect to localhost:PORT into a path, and refuses a port without a forward. The gateway forward origin needs the session, sets jad-fwd through /_jad/open/REPO/PORT, removes __Host-jad and jad-fwd before the dev server, and refuses another Host (TestGatewayForwards). The Ports view lists ports and forwards (ports.test.ts). make check and make integration pass.
