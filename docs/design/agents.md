# Agents

How agent binaries are installed on the host, laid out for the launcher, and
checked on each run.

## Install

- Agents are installed on the host under `~/.agentbox/bin/<agent>/<version>/`,
  which is mounted read-only into the sandbox. A file `current` in the agent's
  directory names the selected version.
- A version becomes a directory name and comes from untrusted input - a network
  response or an `agent use` argument - so it must be a single path component
  of `[A-Za-z0-9._-]`, and `.` and `..` are refused.
- An install resolves the versions of all the agents it was given in parallel,
  then downloads them in parallel. A name given twice is installed once: each
  version directory must have exactly one writer.
- The config directories of each agent are bind-mounted from the host. Most sit
  at `~/.<agent>`; opencode and ralphex use XDG paths, and codex also gets
  `~/.agents`.
- How each agent fetches its release: claude reads the version from its
  `/latest` endpoint, capped at 1 KiB; codex's release tag is
  `rust-v<version>`, and only its static musl build exists for Linux
  ([quirks](../quirks.md#codex)); cursor and pi ship their files under a
  top-level directory (`dist-package/`, `pi/`) that the extraction strips;
  ralphex names its architectures the Go way (`amd64`, `arm64`). Which agents
  are verified against a checksum is in [download](download.md#checksums).

## Layout

- The in-sandbox launcher execs one fixed path per agent,
  `<agent>/<version>/<binary>`, so that path has to lead to a real binary, and
  the version directory has to be a complete install behind it. `cursor`, `pi`
  and `codex` keep their vendor layout verbatim: `cursor` and `pi` load
  siblings by relative path, and `codex` checks that it runs from a complete
  package before it starts its background server - a manifest next to `bin/`,
  plus the helper, `rg` and `bwrap` at their package paths.
  [ADR 8](../adr/0008-the-codex-package-is-kept-whole.md)

## Codex

- The codex bundle keeps its binary one level down in `bin/`, so agentbox adds
  one thing on top of the vendor tree: a relative symlink `codex -> bin/codex`
  at the version root. This is the same link codex creates in its own managed
  copy of the package, so it is part of the layout codex expects rather than a
  foreign file in it. codex resolves its own executable through the link, so it
  still finds the package around the real file, and the launcher keeps a single
  path shape. The link is created last, after the whole archive is on disk, so
  it doubles as the mark of a finished install. An archive that already ships
  the same link is accepted; any other entry under that name fails the install.
- The link sits inside the `~/.agentbox/bin` bind mount, where `current` is a
  plain file rather than a symlink because of Docker VM cache issues
  ([quirks](../quirks.md#docker-and-compose)). The link differs in that it is
  written once at install and never repointed. It was checked in a Linux
  container only; Docker Desktop for macOS is not verified.
- Nothing in the bundle is dropped, even the parts the sandbox cannot use
  (`bwrap` cannot create a namespace without `CAP_SYS_ADMIN`, see
  [container capabilities](sandbox.md#container-capabilities)). The install
  check looks only at what agentbox itself relies on - the manifest, an
  executable `bin/codex` and the link - and does not mirror codex's list. The
  background server also needs `ps` to track its process, so the image installs
  `procps`. [ADR 8](../adr/0008-the-codex-package-is-kept-whole.md)
- The extraction takes file modes from the archive, so a release whose
  `bin/codex` has no execute bit fails the install check instead of being
  installed.
- To run that server codex copies its whole package into `~/.codex/packages`
  and starts it from the copy. `~/.codex` is a bind mount of the host's
  directory, so a named volume shared across agentbox projects is mounted over
  `packages` - the same nested-mount scheme as the tool caches. The copy is
  about 400 MB of Linux binaries the host has no use for, and the volume keeps
  it warm across runs instead of landing it on the host disk. The lock and pid
  files of the server stay in the shared `~/.codex`; a codex running on the
  host at the same time as one in a sandbox was not tested.
- The test fixture `codexBundleEntries` copies the real `rust-v0.147.0` package
  asset, directory entries included; later releases add more files under
  `codex-resources/`.

## opencode

- opencode 2 keeps one background service per state directory and writes its
  address into `service.json` there. The state directory is a bind mount shared
  by all the sandboxes, and the address is `127.0.0.1`, so a second sandbox
  cannot reach the service of the first one. It starts its own and takes the
  file over, and the first service shuts down
  ([quirks](../quirks.md#opencode)).
- So the sandbox sets `disabled` in the opencode service config: each opencode
  launch runs its own private server, which lives as long as that launch.
  [ADR 10](../adr/0010-the-opencode-service-is-off-in-the-sandbox.md)
- The setting is in `~/.agentbox/opencode/service.json`, mounted read-only over
  `~/.config/opencode/service.json`, so the host's opencode keeps its own
  config. It is created once, and an existing file is never touched.
- `pair` and `machine` need the service and do not work in the sandbox. The
  command they suggest, `opencode service unset disabled`, and
  `opencode service start` fail there, because both write the mounted file.
- The host's `~/.config/opencode/service.json` is created as `{}` when missing.
  Docker would otherwise create it empty as the mount point
  ([quirks](../quirks.md#docker-and-compose)), and opencode does not start with
  an empty one.

Known limits:

- The session database is shared with the host. When the background service
  starts on the host, it continues every session that is marked as running: one
  an agent is working on in a sandbox, and one whose opencode was closed in the
  middle of work. The agent then runs on the host, outside the sandbox. A
  session that finished its answer is not affected. This follows from a test
  with two services; a host and a sandbox were not tested together. A user
  avoids it with `opencode service set disabled true` on the host; agentbox
  does not set it, because it is the user's own config.
- When opencode on the host replaces its `service.json` while a sandbox runs,
  the sandbox can lose the mount over it, and with it the `disabled` setting,
  until it is started again. opencode replaces the file on its first launch, to
  save a password, and on `opencode service set`. This was not tested with a
  real container.

## Stale installs

- An existing version directory normally skips the download: for most agents
  the directory existing is the whole check, and an agent that needs more opts
  in by implementing the layout check itself. codex does - it rejects a
  directory written by an older layout - and the caller then drops that
  directory and re-seeds it. The check does not look at the codex version, so a
  pinned codex older than 0.162 in the old flat layout is rejected too, even if
  it could still start from it. Such a user gets the stale-install warning on
  every run; older versions were not tested with the new layout.
- An install codex refuses to start from - a bare binary, or a bundle trimmed
  to its binaries - is a broken install that still looks complete. A completed
  version directory is reused as-is rather than re-downloaded into; a rejected
  one is cleared before the re-seed, never extracted over, or the install would
  end up a mix of two layouts. The re-seed is non-atomic, so without the
  reject-and-reseed step a layout fix would reach a user only once the vendor
  happened to publish a new version.
- A stale install is reported with the command that repairs it wherever
  agentbox meets one - `agent use`, `agent`, `init`, and every `run`, including
  the ones that attach to a container already up.
  [ADR 9](../adr/0009-a-stale-install-is-reported-not-repaired.md) `init` warns
  only when it succeeds: when it fails, the advice must not compete with the
  error it already printed.
- The same warning covers any agent whose selected version directory is simply
  gone, and any agent whose directory holds anything at all with no version
  selected - either way the launcher has nothing to exec, and reinstalling is
  the same remedy. Only a directory that is absent or empty, or one that cannot
  be read, stays silent, deliberately: a never-installed agent and an install
  that failed before it wrote anything are the same state, so warning would
  fire for every agent the user chose not to install. That is also exactly the
  test that decides whether a first run installs everything, so a directory
  counted as installed can never be silently skipped here. The warning says the
  remedy plainly - `agent update` installs the latest version, so a user
  sitting on a deliberately pinned older one knows the advice costs them the
  pin.
