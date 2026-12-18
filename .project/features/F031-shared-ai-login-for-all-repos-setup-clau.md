---
id: F031
title: Shared AI login for all repos: setup, Claude token, Codex ChatGPT file
status: done
phase: P07
tags: [secrets, ai]
decisions: [ADR-006]
files: [internal/proto/proto.go, internal/guest/, internal/daemon/login.go, internal/daemon/login_test.go, internal/daemon/daemon.go, internal/daemon/api.go, internal/daemon/topics.go, internal/paths/paths.go, cmd/aditor/login.go, web/src/SecretsPanel.svelte, web/src/lib/types.ts, README.md, docs/threat-model.md]
---

## Goal
One login of Claude and of Codex serves all repos. Only the login is shared, nothing else of the home of an agent.

## Requirements

## Acceptance
Unit tests: a login for all repos serves a repo without an own login, an own login wins, the setting survives a reload, a token with two lines and a kind of the other agent are refused, ~/.claude.json gets hasCompletedOnboarding if missing, no value in the audit log (TestDefaultLoginServesReposWithoutOwnLogin); import-codex reads CODEX_HOME/auth.json, a file without a ChatGPT login or account is refused, the file goes into the container with mode 0600, a newer file of the same account comes back, one of another account is refused and audited, an older one is replaced at the next start, a newer one at a start is taken first (TestCodexLoginFileGoesInAndNewerComesBack). In a real container: the file arrived as /home/aditor/.codex/auth.json mode 0600 in a 0700 directory; at the end of the codex session the newer file went to the store (login.pull); a newer file of another account was refused with 'the login file names another account' and the container got the store copy back; the audit log holds no token. In Firefox the Secrets view shows Agent logins (all repos) with Import for codex-chatgpt. make test passes; docs lint 0 hard findings. Not tested: a real Claude or Codex login, which needs the tokens of the user.
