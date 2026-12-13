# 10. The opencode service is off in the sandbox

Status: accepted. Where it applies: [agents](../design/agents.md#opencode).

## Context

opencode 2 runs a background service and registers it in its state directory,
which all the sandboxes share. Two sandboxes cannot reach each other's service,
so each one replaces the other's, and the open sessions lose their connection.

## Decision

The sandbox mounts its own opencode service config, with `disabled` set, over
`~/.config/opencode/service.json`, so each opencode launch runs a private
server.

## Options turned down

- A separate state directory per sandbox: the services stop replacing each
  other, but the session database stays shared, and a starting service resumes
  every session marked as running. Tested with opencode 2.5.1: the second
  sandbox continued a task the first one was still working on.
- A separate mount for the `service.json` of the state directory alone:
  opencode replaces the file by a rename, which fails on a mount point.
- `--standalone` in the launcher: opencode 1 does not know the flag, and
  opencode 2 refuses it together with `--server` and for `pair`.
- A separate session database for the sandboxes: it would also remove the known
  limit below, but the session history would no longer be shared with the host.

## Consequences

- Work in a session stops when its opencode is closed; before, the service kept
  it running until the container stopped.
- A background service started on the host continues, outside the sandbox, a
  session that is running in a sandbox or was closed there in the middle of
  work. This is accepted as a [known limit](../design/agents.md#opencode).
