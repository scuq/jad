---
id: F048
title: PWA: workbench header as title bar
status: done
phase:
tags: [web]
decisions: []
files: [web/public/manifest.webmanifest, web/src/Workbench.svelte, README.md, CHANGELOG.md]
---

## Goal
In the installed app, the window shows the icon and the name one time: the workbench header is the title bar.

## Requirements
- The manifest sets display_override window-controls-overlay, with standalone as the fallback.
- In display-mode window-controls-overlay, the header keeps the area of the window buttons free (env titlebar-area-*), drags the window, and its buttons take clicks.
- In an app window with a title bar of the browser (jad open --app, or display-mode standalone), the header does not show the logo and the name.
- A browser tab looks as before.

## Acceptance
The manifest sets display_override window-controls-overlay with standalone as fallback. In window-controls-overlay mode the header keeps the titlebar-area free, drags the window, and its buttons take clicks. In jad open --app and standalone mode the header hides the logo and the name. A browser tab shows the header as before.
