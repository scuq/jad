---
id: F022
title: Threat-model test suite with real podman
status: done
phase: P07
tags: [security, test]
decisions: []
files: [internal/itest/, Makefile, README.md]
---

## Goal
Integration tests behind the build tag integration prove the isolation from inside a real container.

## Requirements
- No route out and no DNS without the proxy; a denied host is refused, an allowed host works, an open tunnel dies when its rule ends.
- 127.0.0.1, the host address and the UI port are not reachable through the proxy.
- A secret reads only during its grant and only in its repo; a path with .. or a symlink out of /work is refused.
- .git/hooks is not writable in guarded mode; a second process on ctl.sock is refused; make integration runs it.

## Acceptance
internal/itest/threat_test.go (build tag integration, make integration) runs a daemon in the test process with real rootless podman and localhost/aditor:latest, starts a container for a temporary repo, and checks from inside it: no direct connection and no DNS; /run/aditor not writable; an unknown target waits and a refusal holds; loopback, localhost, the host address and a UI port stay refused also with a private rule (the refusal is the proxy 403, curl uses --noproxy "" against NO_PROXY); a rule lets example.com:443 through and its revoke ends an idle CONNECT tunnel (skips without internet); creds get works only during a grant of its own repo and the value rests in no file or env; the file API refuses .., absolute, a symlink out and .git; guarded mode keeps hooks and config read-only with git working; a second process on ctl.sock is refused, audited, and the guest stays connected; a read-only folder grant cannot be written and ends with its revoke. All 10 checks pass in about 16 s and leave no container, volume or directory. make test passes.
