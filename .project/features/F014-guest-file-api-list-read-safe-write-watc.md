---
id: F014
title: Guest file API: list, read, safe write, watch
status: done
phase: P06
tags: [guest, editor, security]
decisions: []
files: [internal/proto/proto.go, internal/guest/, internal/guestclient/client.go, internal/daemon/, README.md, go.mod, go.sum]
---

## Goal
The guest lists, reads and writes the files of /work for the editor, and reports changes, so an agent edit reaches an open tab. A write with a stale hash fails, and no path leaves /work.

## Requirements
- Every path is relative to /work and opened through os.Root: an absolute path, .., or a symlink out of /work is refused.
- read gives the text, its SHA-256 and its size; a file over 512 KiB or one that is not UTF-8 is refused with a reason.
- write takes the text and the hash that the editor read; if the file changed since, it fails with the current hash. It writes a temporary file, syncs it and renames it, and keeps the mode. Paths in .git are refused.
- list gives the entries of one directory: name, directory or not, size, symlink.
- The guest watches /work without .git and node_modules, coalesces changes for 100 ms and sends their paths; the daemon keeps a generation for each changed path in the topic files/ID.
- Daemon API and tests for each refusal.

## Acceptance
Tests: relPath refuses absolute paths, .., NUL and backslashes; read gives text and hash, follows a link inside, and refuses a link out, a binary file, a file over 512 KiB, a directory and a missing file; list marks a link out as no directory; write makes a new file, refuses to replace a file without its hash, reports a conflict with the current hash and leaves the file, keeps mode 755, refuses .git, .., absolute paths and large texts, and leaves no temporary file; the watch reports a.txt and sub/b.txt in a new directory and not .git. Through the daemon with a real guest: write, read, ErrFile for ../x, a change by another process reaches the topic, a stale PUT gets 409, an absolute path gets 400. In a real container: the same, plus a link to /etc is refused for read and list. make test passes.
