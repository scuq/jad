---
id: F087
title: Playwright with headless Chromium in the image
status: done
phase:
tags: [image]
decisions: []
files: [assets/Containerfile, README.md, CHANGELOG.md]
---

## Goal
An agent runs browser end-to-end tests against a dev server in its container, with no download and no network.

## Requirements

## Acceptance
jad image build with the new recipe gives Playwright 1.66.1 and the headless shell of Chromium in /opt/playwright, owned by uid 1000. In a container with --network=none, --cap-drop=ALL, no-new-privileges, and keep-id, chromium.launch() loads a page of a node server on 127.0.0.1:18080 and reads its title. --only-shell keeps the image at 2.53 GB, against 1.9 GB before and 2.96 GB with the full browser. make test passes.
