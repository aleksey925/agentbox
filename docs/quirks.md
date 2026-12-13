# Quirks

Facts about the systems agentbox runs on and the agents it installs that no
spec says and that were found by hitting them. A rule cites a fact in a few
words; the fact itself is written here.

## Docker and compose

- A bind mount whose source file does not exist makes Docker create the source
  as a directory. [cli](design/cli.md#run)
- A file mounted inside another bind mount needs a file to mount over; when it
  is missing, Docker creates an empty one, which stays on the host.
  [agents](design/agents.md#opencode)
- A fresh named volume mounted on a path the image does not have is created
  `root:root`, so a non-root user cannot write it.
  [sandbox](design/sandbox.md#compose-files),
  [masking](design/masking.md#mechanism)
- A volume mounted at a deeper path wins over a bind of its parent, whatever
  the order of the compose entries. [masking](design/masking.md#mechanism)
- The short volume syntax `src:dst:ro` splits on colons, so a path with a colon
  or a space breaks it; the long syntax does not.
  [sandbox](design/sandbox.md#compose-files)
- compose warns that a volume was created for a different project when another
  project created it first; a volume created up front with
  `docker volume create` does not get the warning.
  [sandbox](design/sandbox.md#compose-files)
- `docker exec` reads an argument that starts with `-` as a flag, a container
  ID included, unless it comes after `--`.
  [sandbox](design/sandbox.md#resolved-on-each-launch)
- `docker exec` starts in the image's `WORKDIR`, not in the `working_dir`
  compose set for the run. [sandbox](design/sandbox.md#resolved-on-each-launch)
- Without the `AUDIT_WRITE` capability, sudo prints
  `unable to send audit message` on every call.
  [sandbox](design/sandbox.md#container-capabilities)
- A symlink that is repointed inside a bind mount can show a stale target from
  the Docker VM's cache. The platform where this was seen is not recorded.
  [agents](design/agents.md#codex)
- When the docker binary is missing, running it leaves stderr empty, so the
  exec error is the only message to show.
  [sandbox](design/sandbox.md#compose-files)
- `bwrap` cannot create a namespace without `CAP_SYS_ADMIN`, which the
  container does not have. [agents](design/agents.md#codex)

## Docker Desktop for macOS

- The project bind goes through a live file-sharing layer: deleting a masked
  directory on the host while the sandbox runs detaches its volume.
  [masking](design/masking.md#limits)

## Git

- `git rev-parse --git-common-dir` gives the shared git dir, where config and
  hooks live, also from a worktree whose `.git` is a file.
  [sandbox](design/sandbox.md#git-exec-surface)
- A worktree's `config.worktree` can set `core.hooksPath` when
  `extensions.worktreeConfig` is enabled.
  [sandbox](design/sandbox.md#git-exec-surface)

## Go

- Go does not re-verify module sources already extracted to its cache on each
  build. [ADR 5](adr/0005-tool-caches-stay-in-the-sandbox.md)
- `go mod vendor` deletes and recreates `vendor/`, so it fails with EBUSY when
  `vendor/` is a mount point. [ADR 7](adr/0007-vendor-is-not-masked.md)
- `archive/tar` consumes per-file pax and GNU long-name headers itself, but
  hands a pax global header to the caller as an entry.
  [download](design/download.md#extraction)
- The gzip and tar readers check for `io.EOF` by comparison, so a wrapped
  `io.EOF` breaks them. [download](design/download.md#extraction)

## Claude Code

- Its self-update points `~/.local/bin/claude` at its own binary and replaces
  whatever was there. [ADR 2](adr/0002-agent-wrappers-in-usr-local-bin.md)
- It stores `--resume` history under a path derived from the working directory.
  [ADR 3](adr/0003-the-project-keeps-its-host-path.md)

## codex

- Since 0.162 it refuses to start outside a complete package: a manifest next
  to `bin/`, the helper, `rg` and `bwrap`. [agents](design/agents.md#layout)
- It copies its whole package, about 400 MB, into `~/.codex/packages` and
  starts its background server from there; the server needs `ps`.
  [agents](design/agents.md#codex)
- Its package archive is the only codex asset with a published checksum, and
  its Linux build is static musl only, since upstream dropped `linux-gnu`.
  [agents](design/agents.md#install)

## opencode

- Since version 2 its background service checks `service.json` in the state
  directory every few seconds and shuts down when another service has written
  itself there. [agents](design/agents.md#opencode)
- A starting background service resumes every session marked as running in the
  shared database, also one that another live server is running. A session
  keeps the mark when its opencode is closed in the middle of work. A private
  server (`--standalone`, or the service disabled) does not.
  [ADR 10](adr/0010-the-opencode-service-is-off-in-the-sandbox.md)
- It writes its state files by renaming a temporary file over them, which fails
  on a file that is a mount point.
  [ADR 10](adr/0010-the-opencode-service-is-off-in-the-sandbox.md)
- An empty `service.json` in its config directory is an error; `{}` is not.
  [agents](design/agents.md#opencode)

## Other vendors

- opencode publishes checksums only for its desktop builds; cursor publishes
  none, and its version is read from a live install script.
  [download](design/download.md#checksums)
- GitHub redirects `/releases/latest` to the tag page of the latest release,
  and reading the redirect does not count against the API rate limit.
  [download](design/download.md#checksums)

## Homebrew

- Homebrew keeps the real binary under a versioned `Cellar` directory and
  symlinks it onto `PATH`, so the resolved path of a Homebrew binary contains
  `/Cellar/`. [cli](design/cli.md#self)
