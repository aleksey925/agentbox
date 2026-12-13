# 5. Tool caches stay in the sandbox

Status: accepted.

## Context

The host cache is executable surface. Go does not re-verify already-extracted
module sources on each build, so a writable bind mount lets an agent poison a
cached module that the host's `go` later compiles.

## Decision

A preset's dependency cache (Go module cache, uv cache) is a named Docker
volume shared across agentbox projects.

## Rejected options

- A bind mount of the host's real cache (tried): the Go and uv caches were
  mounted this way up to v0.9.0. A poisoned module in it would be compiled by
  the host's `go`.

## Consequences

- A sandbox-local volume keeps the cache writable (the agent can still add
  dependencies) and warm across runs, while a poisoned entry can never reach
  the host.
- The cost is a one-time re-download per volume.
