# 6. Mask volumes nest inside the project bind

Status: accepted. Where it applies: [masking](../design/masking.md#limits).

## Context

On Docker Desktop for macOS, deleting a masked directory on the host while the
sandbox runs detaches its volume, and the path reverts to the project bind
until the next launch.

## Decision

The project stays one bind mount with the mask volumes nested inside it. The
limitation is accepted, and the user keeps a contract: while a sandbox runs, a
masked directory node is never deleted.

## Options turned down

- Binding each top-level entry of the project separately: the only robust fix,
  but it would stop new top-level files from syncing live, a worse tradeoff.
