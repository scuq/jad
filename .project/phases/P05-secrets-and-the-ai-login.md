---
id: P05
title: Secrets and the AI login
status: in_progress
---

## Goal
An encrypted host store, grants with end times, delivery over req.sock only, and the AI login as a secret for each repo.

## Exit criteria
A secret reads in the container only during its grant and only for its repo. Claude starts with a token from the store and no shared volume.
