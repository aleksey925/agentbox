# 3. The project keeps its host path

Status: accepted.

## Context

Agents key per-project state by working directory (e.g. Claude Code stores
`--resume` history under a path derived from the cwd).

## Decision

The project is mounted at the same absolute path it has on the host. The CLI
exports it as `AGENTBOX_PROJECT_PATH`, and the compose file requires it (`:?`).

## Rejected options

- A fixed location in the container (tried): the project was mounted at
  `/home/box/app` up to v0.9.0. Mirroring the host path gives each project its
  own history and lines it up with non-sandbox runs of the same agent.
- Falling back to `${PWD}` when the variable is unset: a direct
  `docker compose` run also skips the launcher's protections (the read-only git
  exec-surface overlay, project-readiness checks) and would otherwise mount a
  weaker sandbox at a guessed path without warning.
