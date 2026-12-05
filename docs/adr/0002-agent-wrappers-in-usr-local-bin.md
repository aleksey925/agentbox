# 2. Agent wrappers live in /usr/local/bin

Status: accepted. Where it applies:
[sandbox](../design/sandbox.md#resolved-on-each-launch).

## Context

Each agent is started through a wrapper script that reads the launch-flags file
and passes the flags on.

## Decision

The per-agent wrapper scripts are installed in root-owned `/usr/local/bin`, and
the image sets `DISABLE_AUTOUPDATER=1`.

## Options turned down

- The user's `~/.local/bin`: Claude Code's self-update points
  `~/.local/bin/claude` at its own binary and would clobber a wrapper there,
  silently dropping the flags.

## Consequences

- `/usr/local/bin` precedes `~/.local/bin` in PATH and the sandbox user cannot
  write it without sudo, so the wrapper wins and survives a self-update;
  `DISABLE_AUTOUPDATER=1` stops the update churn on top.
