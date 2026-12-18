---
id: F045
title: Install trusts the local CA in the browser
status: done
phase:
tags: [web, security]
decisions: []
files: [cmd/jad/trust.go, cmd/jad/trust_test.go, cmd/jad/host.go, cmd/jad/main.go, install.sh, README.md, docs/operator.md, CHANGELOG.md]
---

## Goal
jad install puts the local CA into the browser trust stores of the user, so jad open works after the install without a manual certutil step.

## Requirements

## Acceptance
jad install makes the CA (after the aditor move) and adds it with certutil, trust C,,, nickname jad, to ~/.pki/nssdb (made if missing) and each Firefox profile with cert9.db; a new CA replaces the old entry; without certutil it warns and goes on; --trust=false skips it; jad doctor reports tls trust. TestTrustCAReplacesTheEntry and TestFirefoxDBsTakesOnlyProfilesWithADatabase pass.
