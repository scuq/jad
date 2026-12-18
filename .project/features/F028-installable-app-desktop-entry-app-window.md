---
id: F028
title: Installable app: desktop entry, app window, PWA
status: done
phase: P07
tags: [web, install]
decisions: []
files: [cmd/aditor/host.go, cmd/aditor/open.go, cmd/aditor/open_test.go, internal/web/server.go, internal/web/server_test.go, web/public/, web/index.html, web/src/main.ts, web/sw.js, web/vite.config.ts, web/package.json, README.md]
---

## Goal
aditor appears in the desktop app menu with its icon, opens in its own window, and the browser can install the workbench as a PWA.

## Requirements

## Acceptance
aditor install writes ~/.local/share/applications/aditor.desktop (desktop-file-validate passes) and the icon aditor.svg; aditor open starts the first Chromium-based browser with --app and --class=aditor, else xdg-open, else prints the link (open_test.go); the user ran it as an app window. The server serves manifest.webmanifest as application/manifest+json and sw.js with no-cache (server_test.go). In Firefox, the service worker registers with scope /, the manifest reads as standalone with 4 icons, and the cache aditor-<build> exists. make test passes; README lint has 0 hard findings.
