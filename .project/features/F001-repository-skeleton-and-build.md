---
id: F001
title: Repository skeleton and build
status: done
phase: P01
tags: []
decisions: []
files: [go.mod, Makefile, cmd/, web/, .gitignore]
---

## Goal
A Go module and a Vite project that build into one binary with the client embedded, and a test command for pmm.

## Requirements

## Acceptance
make build gives ./aditor with the client and aditor-guest embedded; aditor version prints the guest hash and the protocol. make test (gofmt, go vet, go test) and make check (biome, svelte-check, vitest) pass.
