---
id: ADR-018
title: Desktop app is a thin Electron shell that pins the jad CA
status: accepted
date: 2026-12-19
tags: [release, web, security]
superseded_by:
files: []
---

## Context
jad open needs a Chromium-based browser for an app window, and the browser must trust the local CA through the keychain or NSS. Some users have no such browser. The web interface is served by the daemon on 127.0.0.1.

## Decision
The desktop app is an Electron shell in desktop/. It gets a one-time login URL and the CA from 'jad open --json', and loads the page of the daemon. It accepts a certificate of 127.0.0.1 or localhost only if the jad CA signed it, and it uses no system trust store for them. Other origins open in the default browser. The app has no copy of the web client, so it does not depend on the version of the daemon. The release builds a tar.gz for Linux and an ad-hoc signed zip for macOS, and install.sh installs them. The macOS app is not notarized.

## Consequences
A change of the web client needs no new app. A change of 'jad open --json' must stay compatible with older apps. On macOS, a download in a browser gets the quarantine flag, so install.sh is the supported path until the app is notarized. On Linux, the Chromium sandbox needs unprivileged user namespaces.
