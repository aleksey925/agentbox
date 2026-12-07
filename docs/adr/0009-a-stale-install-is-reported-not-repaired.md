# 9. A stale install is reported, not repaired

Status: accepted. Where it applies:
[agents](../design/agents.md#stale-installs).

## Context

An agent install can be stale: written by an older layout, or with no version
directory the launcher can exec.

## Decision

agentbox reports a stale install with the command that repairs it, wherever it
meets one.

## Options turned down

- Repairing it behind the user's back: an unannounced ~110 MB download inside
  `agentbox run` costs a session while an ignored warning costs a line of
  stderr.
