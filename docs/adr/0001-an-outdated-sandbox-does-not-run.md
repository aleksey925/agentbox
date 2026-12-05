# 1. An outdated sandbox does not run

Status: accepted. Where it applies: [skeleton](../design/skeleton.md#versions).

## Context

The binary embeds exactly one set of template versions and cannot run an older
compose, because the runtime state it injects has no meaning in the old layout.

## Decision

When any managed file of a project is older than the binary, `run` refuses to
start and points at `agentbox upgrade`. `init` refuses to seed a project from a
stale skeleton and points at `agentbox init skeleton --force`.

## Options turned down

- Keep the old schema runnable: for a security tool, keeping the weaker old
  jail runnable would be a misfeature, so the forced step is intended; the
  version only makes it safe and visible.
- Warn and run anyway: a hard block, not a warning, so a mismatched sandbox is
  never mounted silently.

## Consequences

- The version turns an unavoidable forced migration into an explicit, auditable
  one.
- Staying on an old schema means pinning the old binary (the two move
  together); deviating from the current schema means `local.yml` overrides,
  which survive upgrades - not freezing a version.
