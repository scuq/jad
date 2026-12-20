---
id: ADR-020
title: Signed apt repository on GitHub Pages
status: accepted
date: 2026-12-20
tags: [release, packaging]
superseded_by:
files: []
---

## Context
install.sh puts jad in ~/.local/bin for each user, with no update through the package manager. Debian and Ubuntu hosts, and the gateway of ADR-019, need jad from apt, signed, with no server of our own.

## Decision
- The workflow pages.yml runs after each successful release (workflow_run on the default branch, so the github-pages environment needs no tag rule) and by hand. It downloads the Linux binaries of the latest release, checks them against SHA256SUMS, and builds jad_VERSION_amd64.deb and jad_VERSION_arm64.deb with dpkg-deb (packaging/deb/build.sh).
- The package installs /usr/bin/jad. It depends on libc6 (>= 2.31) and libpam0g, and recommends podman, uidmap, and libnss3-tools. It has no maintainer scripts: each user still runs jad install, and the administrator runs jad gateway install.
- packaging/apt/repo.sh builds a flat-free apt repository (dists/stable/main, pool/main) with apt-ftparchive and signs Release and InRelease with the ed25519 key in the secret APT_SIGNING_KEY. The public key is jad.asc in the site and packaging/apt/jad.asc in the repository.
- The site holds only the packages of the latest release, and index.html with the install commands. actions/deploy-pages publishes it.
- jad gateway install uses /usr/bin/jad in the units when it runs from there, and copies to /usr/local/bin/jad only otherwise.

## Consequences
apt upgrade updates jad, and the gateway restarts only through jad gateway install. A lost key needs a new key and a new keyring on each host. The desktop app stays with install.sh. An older version is not in the repository.
