---
id: ADR-012
title: Project name is jad
status: accepted
date: 2026-12-18
tags: [build, release]
superseded_by:
files: []
---

## Context
The project changes its name from aditor to jad, short for Jadzia. v0.1.0 is released under the name aditor, so hosts have state under the old names: ~/.config/aditor, ~/.local/state/aditor, containers with the labels io.aditor.*, the home volumes aditor-home-ID, the image localhost/aditor, aditor.service, /etc/pam.d/aditor, and browser keys aditor.*. The logo stays.

## Decision
All names in the source become jad: the module github.com/scuq/jad, the binaries jad and jad-guest, the paths, labels, volumes, images, the container user and home /home/jad, the unit, the PAM service, the cookie, the browser keys, and the chat line types jad_*. The project moves the old state once and keeps no second name in use: the daemon renames the old directories if the new ones do not exist, removes the containers of aditor, and copies each old home volume with podman volume export and import. It keeps the old volume for the user to remove. jad install stops and removes aditor.service, its menu entry and icon. The daemon uses /etc/pam.d/aditor while /etc/pam.d/jad does not exist. The image links /home/aditor to /home/jad. The web client moves aditor.* keys to jad.* and deletes the old caches. Accepted records of .project keep the old name.

## Consequences
An update from aditor needs a start of each repo and a new web login. The migration code in internal/paths/legacy.go, internal/daemon/legacy.go, web/src/lib/legacy.ts, cmd/jad/host.go and cmd/jad/daemon.go stays until 1.0.0, then it can go. The GitHub repository becomes scuq/jad. The guest protocol stays 3, because 3 is not released and every container of aditor is removed.
