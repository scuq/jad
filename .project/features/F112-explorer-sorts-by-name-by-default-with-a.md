---
id: F112
title: Explorer sorts by name by default, with a sort menu on a long press
status: done
phase:
tags: [web, editor]
decisions: []
files: [web/src/Editor.svelte, web/src/lib/editor.ts, web/src/lib/editor.test.ts, web/src/lib/prefs.svelte.ts, README.md, CHANGELOG.md]
---

## Goal
The explorer sorts by name from A to Z by default, as a file manager does. A click on the sort button turns the order around, and a long press or a right click opens a menu with all sort orders.

## Requirements

## Acceptance
FileSort has name, name-desc, oldest and newest, and the default is name (A to Z, numeric collation, directories first). A click turns the direction (reverseSort), a press of 450 ms or a right click opens a menu with the four orders, which an outside click or Escape closes. localStorage jad.fileSort keeps the choice. vitest covers name-desc and reverseSort, make check passes. Not checked in a browser.
