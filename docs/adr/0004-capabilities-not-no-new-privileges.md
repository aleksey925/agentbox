# 4. Trim capabilities, not no-new-privileges

Status: accepted. Where it applies:
[sandbox](../design/sandbox.md#container-capabilities).

## Context

The agent runs as a non-root user with passwordless sudo, and root inside the
container is bounded by its Linux capability set.

## Decision

The capability set is the lever: agentbox drops `NET_RAW` and `MKNOD` on top of
Docker's defaults, and `no-new-privileges` is not set.

## Options turned down

- `no-new-privileges`: it blocks setuid and so would break sudo.

## Consequences

- No raw sockets, so `ping`/`tcpdump` stop working; a project that needs them
  adds the capability back in its own `local.yml`.
