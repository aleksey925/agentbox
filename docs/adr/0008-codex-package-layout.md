# 8. The codex package is kept whole

Status: accepted.

## Context

codex checks that it runs from a complete package before it starts its
background server - a manifest next to `bin/`, plus the helper, `rg` and
`bwrap` at their package paths.

## Decision

agentbox installs the codex package archive as the vendor ships it and drops
nothing from it; the one thing it adds is the link `codex -> bin/codex` the
launcher execs. The install check looks only at what agentbox itself relies on.

## Rejected options

- The bare codex binary alone (tried): it fails without its helper binary,
  which codex looks for next to its own executable.
- Trimming the bundle to the binaries (tried): agentbox moved the contents of
  `bin/` to the version root and dropped the rest, and codex 0.162 and later
  refuse to start from such a layout.
- Dropping only the parts the sandbox cannot use, such as `bwrap`: which files
  codex requires is its own moving contract, and a guess that goes stale is a
  broken agent.
- An install check that mirrors codex's list of files: the list is codex's to
  change, so a copy of it goes stale the same way.
