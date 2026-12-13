# Sandbox

What the container may do, what it mounts and how, and which values are
resolved on each launch.

## Sandbox config is read-only

- The project is mounted read-write so the agent can edit its code, but the
  files that define the sandbox itself are layered read-only on top of that
  mount. The project's `.agentbox/` (Dockerfile, compose) is never
  agent-writable. An agent that could rewrite its own jail - by accident or
  after being hijacked - would weaken the next build and break containment. The
  read-only layer holds even against in-sandbox root, since remounting it needs
  a capability the container does not carry. The user still owns these files
  and edits them from the host.

## Git exec surface

- The same protection extends to a git project's exec surface - `.git/hooks`
  and `.git/config` (which can point at hooks via `core.hooksPath`, filters, or
  `fsmonitor`). Writing either would run code on the host the next time git
  touches the repo, so both are mounted read-only. config staying read-only
  also confines the agent to the remotes the user already configured.
- The surface includes git dirs nested inside `.git`: each submodule git dir
  under `.git/modules/` carries its own hooks and config, and each worktree's
  `config.worktree` under `.git/worktrees/` can set `core.hooksPath` - a hook
  planted there runs on the host just like a top-level one.
- A submodule at path `a/b` keeps its git dir at `modules/a/b`, so the scan
  takes a directory under `modules/` for a git dir when it holds a `HEAD` file.
  It does not descend into a git dir it found other than through that dir's own
  `modules/`, which keeps it out of large trees like `objects/`.
- A missing surface entry is created empty at launch so it can be mounted;
  skipped, the agent could create it from inside the sandbox.
- This overlay is generated live per launch rather than copied from the
  skeleton, because it is conditional: it applies only when the project is a
  git repo, and the real git dir is resolved at launch (it can sit outside the
  project in worktrees and submodules, where it is not mounted and so needs no
  protection). The git dir is resolved with `git rev-parse --git-common-dir`,
  which gives the shared dir where config and hooks live, also for a worktree
  whose `.git` is a file.
- The check fails closed: a `.git` that exists but cannot be resolved (git
  missing, `safe.directory` refusal) aborts the launch instead of silently
  starting an unprotected sandbox.

## Container capabilities

- The container is the security boundary, so the agent is free inside it: it
  runs as a non-root user with passwordless sudo, which keeps in-container work
  convenient (e.g. `apt install`). sudo is not a host risk, because root inside
  is still bounded by the container's Linux capability set - sudo can reach
  that ceiling, never exceed it.
- So the lever is the capability set, not sudo. Docker's default set already
  omits the dangerous ones (`SYS_ADMIN`, `NET_ADMIN`, `SYS_MODULE`, ...); on
  top of that agentbox drops `NET_RAW` and `MKNOD`, which a normal dev workflow
  never needs and only sudo-as-root could otherwise use. The cost is small and
  explicit - no raw sockets, so `ping`/`tcpdump` stop working; a project that
  needs them adds the capability back in its own `local.yml`.
- The rest is kept on purpose:
  `SETUID`/`SETGID`/`CHOWN`/`DAC_OVERRIDE`/`FOWNER`/`FSETID`/`SETFCAP` because
  apt and sudo need them, `SYS_CHROOT` and `NET_BIND_SERVICE` because chroot
  builds and binding privileged ports are occasional but real dev needs.
  `AUDIT_WRITE` is kept too: dropping it only stops the container forging
  entries in the host audit log (negligible on a dev machine) while making sudo
  print an `unable to send audit message` warning on every call.
- `no-new-privileges` is intentionally not set - trimming capabilities is the
  chosen lever instead. [ADR 4](../adr/0004-limiting-root-in-the-sandbox.md)
- A generous `pids_limit` is set alongside as a cheap guard against a fork bomb
  exhausting the host's process table - high enough not to bite real parallel
  builds, and overridable in `local.yml`. Memory and CPU caps are deliberately
  left unset by default, because a fixed limit would OOM-kill legitimate heavy
  builds; a project sets them in its own `local.yml`.

## Resolved on each launch

- Values that vary per user or per project are resolved live on every launch by
  the in-sandbox launcher, never compiled into the image. The image is shared
  across all projects. Baking in a per-project value would force an image
  rebuild on every change and make one project's settings leak into others.
  Resolving live means an edit applies to the next launch even inside a running
  sandbox.
- Agent launch flags live in a global, user-owned file read on each launch. No
  flags are imposed by default, so a cautious user is never surprised by a
  permissive mode they did not pick. The format is line-based (one agent per
  line, `*` for any agent) rather than YAML, because the launcher is plain bash
  with no YAML parser.
- The flags file is `~/.agentbox/flags/agent-flags`, mounted read-only into the
  sandbox. It is created once with every agent as a commented-out line,
  together with the flags `SuggestedFlags` returns for it - none for any agent
  today - and an existing file is never touched.
- The per-agent wrapper scripts that read this file are installed in root-owned
  `/usr/local/bin`, not the user's `~/.local/bin`, where they were up to
  v0.9.0: Claude Code's self-update points `~/.local/bin/claude` at its own
  binary and would clobber a wrapper there, silently dropping the flags
  ([quirks](../quirks.md#claude-code)). `/usr/local/bin` precedes
  `~/.local/bin` in PATH and the sandbox user cannot write it without sudo, so
  the wrapper wins and survives a self-update; `DISABLE_AUTOUPDATER=1` stops
  the update churn on top.
- The project is mounted at the same absolute path it has on the host, not a
  fixed location. [ADR 3](../adr/0003-project-path-in-the-sandbox.md) The CLI
  exports this path as `AGENTBOX_PROJECT_PATH`; the compose file requires it
  (`:?`) rather than falling back to `${PWD}`, so a direct `docker compose` run
  leaves it unset and fails loudly.
- Attaching to a running container (`docker exec`) passes the container's
  working dir, read with `docker inspect`, as `-w`: the project path is set by
  compose's `working_dir` at run time, while `docker exec` starts in the
  image's `WORKDIR`. When `docker inspect` fails, no `-w` is passed. The
  container ID is placed after `--`, so a value from `run --container` that
  starts with `-` reaches docker only as the container, never as a flag
  ([quirks](../quirks.md#docker-and-compose)).

## Compose files

- `run` passes the versioned compose files of `.agentbox/` and `local.yml` in
  this order: the core file first, the rest alphabetically, `local.yml` last.
  The core file is required: a lone `local.yml` defines no service.
- The live overlays - the read-only git surface and [masking](masking.md) - are
  written as temporary compose files and appended to `run`, never to `build`.
  When there is nothing to add, no file is written. They use the long volume
  syntax, because the short `src:dst:ro` form breaks on paths with spaces or
  colons.
- Every project builds its image as `agentbox:local`, which must match `image:`
  in the core template. The tag is shared, so removing it makes the next run
  rebuild from the current Dockerfile; an image that is already gone is not an
  error. [skeleton](skeleton.md#upgrade)
- The volumes shared by all projects (`SharedVolumes`) are declared `external`
  in the templates, so compose does not create them; agentbox creates them with
  `docker volume create` before each run and before `upgrade` builds an image.
  This also keeps compose from warning that a volume was created for a
  different project. The list must match the external volumes the templates
  declare, and a test checks it.
- When a docker command fails with an empty stderr, the exec error is shown
  instead ([quirks](../quirks.md#docker-and-compose)).
- Every target of a named volume in a template is created in the Dockerfile
  after `USER box`, and a test checks it. Docker creates a fresh named volume
  on a path missing from the image as `root:root`, so the non-root user could
  not write it ([quirks](../quirks.md#docker-and-compose)).

## Caches

- A preset's dependency cache (Go module cache, uv cache) is a named Docker
  volume shared across agentbox projects, never a bind mount of the host's real
  cache - the same scheme the mise and opencode caches already use. A project
  that deliberately wants the host cache mounts it in its own `local.yml`.
  [ADR 5](../adr/0005-tool-cache-storage.md)
- The packages codex copies to run its background server live in a shared named
  volume too. [agents](agents.md#codex)
