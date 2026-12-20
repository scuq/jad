---
id: F074
title: Host repo finds commands of zshrc and runs the login shell
status: done
phase:
tags: [guest, macos]
decisions: []
files: [internal/guest/hostpath.go, internal/guest/hostpath_test.go, internal/guest/session.go, README.md, CHANGELOG.md]
---

## Goal
A host repo finds claude and the other commands whose directory only ~/.zshrc or ~/.bashrc adds to PATH, and its shell session runs the login shell of the user.

## Requirements

## Acceptance
SetHostEnv reads PATH between markers from shell -ilc, else -lc (TestParsePath, TestLoginPathOfAShell), adds ~/.local/bin, /usr/local/bin and /opt/homebrew/bin if they exist (TestWithDirs), and sets SHELL to the login shell from SHELL, dscl, or /etc/passwd (TestShells). A shell session of a host repo runs that shell with -l (TestShellArgv). go vet passes for darwin/arm64. make test passes.
