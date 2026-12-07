# 7. vendor/ is not masked

Status: accepted. Where it applies: [masking](../design/masking.md#limits).

## Context

Masking fits only host-built artifacts the container rebuilds anyway. Go's
`vendor/` is rebuilt in place by `go mod vendor`, which deletes and recreates
the directory.

## Decision

`vendor/` is not among the directories detected for masking. A user who wants
it masked adds the line by hand.

## Options turned down

- Masking `vendor/`: masking turns it into a mount point that cannot be removed
  (`go mod vendor` then fails with EBUSY), and buys no compatibility since
  `vendor/` is portable source.
