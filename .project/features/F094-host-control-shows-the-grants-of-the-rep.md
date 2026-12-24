---
id: F094
title: Host control shows the grants of the repo that asks
status: done
phase:
tags: [web, egress]
decisions: []
files: [web/src/HostDrawer.svelte, README.md, CHANGELOG.md]
---

## Goal
The answer to a request has the grants of the repo that asks beside it.

## Requirements

## Acceptance
With a waiting egress or secret request, the drawer subscribes to the rules, secret grants, and folder grants of the repo of the request with the earliest deadline, and the heading names it, with 'the repo of the oldest request' when it is not the selected repo. Without a request, it shows the selected repo. svelte-check passes with 0 errors, make check passes. Not checked in a browser.
