---
id: ADR-006
title: One AI login for all repos
status: accepted
date: 2026-12-18
tags: [secrets, security]
superseded_by:
files: []
---

## Context
ADR-004 gives each repo its own login: a user with several repos logs in to Claude and Codex once per repo. The user wants one login for all repos, and nothing else shared. A claude setup-token token lasts one year and has no refresh. A Codex ChatGPT login is the file ~/.codex/auth.json, whose refresh token changes when Codex refreshes it.

## Decision
The daemon keeps one default login for each agent, used by each repo without its own login. Secrets stay in the store on the host as ADR-004 says. A login of an environment kind goes into the environment of the agent session only. The kind codex-chatgpt is a file: at each start of a codex session, the daemon first takes a newer copy of ~/.codex/auth.json from that container, then writes the store copy into the container. It takes a copy only if it is newer and names the same account, also at the end of a codex session and every 5 minutes. Only the login is shared: each repo keeps its own home volume, settings and history.

## Consequences
A user logs in once for all repos. An agent in any repo can read the shared login, so a login is as safe as the least safe repo: a repo that must not reach it gets its own login. The codex-chatgpt file rests in the home volume of each container that ran codex. A container can push a newer login of the same account to the others, but not one of another account. A codex session that runs while another container refreshes the login can fail at its next refresh and needs a new start. The guest needs the methods home.read and home.write, so a container from an older build needs a restart for codex-chatgpt.
