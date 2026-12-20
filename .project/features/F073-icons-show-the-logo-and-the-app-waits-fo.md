---
id: F073
title: Icons show the logo and the app waits for the daemon
status: done
phase:
tags: [macos, web, release]
decisions: []
files: [assets/icons.py, web/public/icon-192.png, web/public/icon-512.png, web/public/icon-maskable-512.png, desktop/icon.png, desktop/package.json, desktop/.gitignore, desktop/main.js, cmd/jad/client.go, cmd/jad/janitor.go, CHANGELOG.md]
---

## Goal
The PNG icons, the macOS app, and the desktop app show the logo. The desktop app waits for a daemon that starts. The no-daemon hint fits macOS.

## Requirements

## Acceptance
assets/icons.py draws icon-192, icon-512, and the maskable icon from favicon.svg, and desktop/icon.png at 1024 px with the macOS grid; each PNG has visible pixels (alpha up to 224 or 255). electron-builder uses desktop/icon.png for macOS and Linux, and publishes nothing. The app retries jad open --json for 10 s if no daemon answers. The no-daemon hint names jad install --now on macOS. make check passes.
