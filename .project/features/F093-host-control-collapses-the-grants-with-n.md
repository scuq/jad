---
id: F093
title: Host control collapses the grants with no end
status: done
phase:
tags: [web, egress]
decisions: []
files: [web/src/HostDrawer.svelte, README.md, CHANGELOG.md]
---

## Goal
A new request in the host control drawer does not come with a long list of permanent grants.

## Requirements

## Acceptance
The host control drawer lists the grants with an end (a time or the stop of the container), and one row with the count of the grants with no end, marked no end, with Show and Hide (aria-expanded) that list them in place. svelte-check passes with 0 errors, make check passes. Not checked in a browser.
