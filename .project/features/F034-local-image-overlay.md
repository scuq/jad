---
id: F034
title: Local image overlay
status: done
phase:
tags: [image]
decisions: [ADR-007]
files: [assets/embed.go, cmd/aditor/host.go, cmd/aditor/image.go, cmd/aditor/image_test.go, cmd/aditor/main.go, internal/podman/, internal/paths/paths.go, internal/daemon/daemon_test.go, README.md, docs/operator.md]
---

## Goal
A user adds tools to the image of all repos with a local Containerfile on top of the base, and keeps the upstream recipe and its updates.

## Requirements
- image build builds localhost/aditor-base:latest from the embedded recipe, then ~/.config/aditor/image/Containerfile with --build-arg BASE as localhost/aditor:latest and label io.aditor.overlay; without it, it tags the base.
- The build refuses an overlay whose last stage does not come from the base or that ends with a USER other than aditor.
- image init writes an example and never overwrites one. install --image auto and doctor treat a changed overlay or recipe as out of date.
- A folder grant of the overlay directory is refused.

## Acceptance
Unit tests: checkOverlay accepts FROM ${BASE}, the base ref, stages from the base and a builder stage, and refuses another final image or a final USER root/0; overlayHash is stable and changes with a new or changed file; a folder grant of the overlay directory is refused. With stub podman, image build builds the base and tags it without overlay, builds the overlay with --build-arg BASE and the overlay label with it, and refuses FROM debian before the base build; image init refuses to overwrite. make test passes. A real podman build and make integration on the overlaid image remain for a host with podman.
