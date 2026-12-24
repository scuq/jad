---
id: F096
title: A repo row button starts a test container
status: done
phase:
tags: [web, tests]
decisions: [ADR-024, ADR-026]
files: [web/src/TestStart.svelte, web/src/Workbench.svelte, README.md, CHANGELOG.md]
---

## Goal
A test container starts from the repo list, as Share and Stop do, without a visit to the Settings view.

## Requirements

## Acceptance
A running container repo that is no test container has a flask button in its row (title and aria-label name the repo), next to Share and Stop. It opens a modal dialog with Ports, End (15m, 1h, 4h, 8h), and Podman inside, a summary line that names the ports, the end, and the effect of the podman mode, and Start, which posts to /v1/repos/{id}/tests and shows ssh NAME. A bad port disables Start with the reason. Host repos, test containers, and stopped repos have no button. svelte-check 0 errors, make check passes. Not checked in a browser.
