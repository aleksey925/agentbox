# 8. The codex package is kept whole

Status: accepted. Where it applies: [agents](../design/agents.md#layout).

## Context

codex checks that it runs from a complete package before it starts its
background server - a manifest next to `bin/`, plus the helper, `rg` and
`bwrap` at their package paths.

## Decision

agentbox installs the codex package archive as the vendor ships it and drops
nothing from it; the one thing it adds is the link `codex -> bin/codex` the
launcher execs. The install check looks only at what agentbox itself relies on.

## Options turned down

- Trimming the bundle to the binaries, as agentbox did before: it makes codex
  0.162 and later refuse to start.
- Dropping the parts the sandbox cannot use, such as `bwrap`: which files codex
  requires is its own moving contract, and a guess that goes stale is a broken
  agent.
- An install check that mirrors codex's list of files: the same reason, the
  list is codex's to change.
