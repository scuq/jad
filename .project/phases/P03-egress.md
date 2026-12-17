---
id: P03
title: Egress
status: in_progress
---

## Goal
Each container reaches the network only through its own proxy socket in the daemon, by rules with end times.

## Exit criteria
Integration tests prove: no route without the proxy, deny by default, allow works, an open tunnel ends with its rule, loopback and private addresses are refused.
