# Skeleton

How the sandbox configuration is stored, copied into a project, versioned and
upgraded, and how the presets are named.

## Skeleton

- The global skeleton at `~/.agentbox/skeleton/` is the source of all static
  sandbox configuration. A project's `.agentbox/` directory is a plain copy of
  it - never a merge or an overlay. Files sit flat with no nested directories
  and carry a version in their name (e.g. `core.v2.yml`) so a new version shows
  up as a new file the user can diff against. Updates are explicit: nothing
  auto-updates, the user reinitializes when they choose. A single, copy-only
  source makes the same skeleton always produce the same project config, and
  the user can edit the template, though `upgrade` and `init skeleton` write it
  again ([upgrade](#upgrade)).
- Deviation: a project's `local.yml` holds project-specific overrides and is
  never overwritten on reinit.
- Deviation: configuration that depends on per-launch state is generated live
  rather than copied from the skeleton - see
  [the git exec surface](sandbox.md#git-exec-surface),
  [resolved on each launch](sandbox.md#resolved-on-each-launch) and
  [masking](masking.md). The skeleton stays the source for everything static.
- `init skeleton` deletes the whole skeleton directory and writes it again: it
  is managed by agentbox. The macOS `.DS_Store` and `._*` files are never
  copied out of it.

## Copy into a project

- A reinit keeps the user-owned files of `.agentbox/` - `local.yml`,
  `.gitignore` and `masked-dirs` - and reseeds everything else from the
  skeleton.
- A `.agentbox` that is a symlink or not a directory is refused. A cloned repo
  can commit `.agentbox -> ..`, and the reseed would then delete the target's
  contents while the copy lands outside the project.
- A symlink in the skeleton is skipped, so a link like
  `core.v1.yml -> ~/.ssh/id_rsa` cannot copy its target into the project. Each
  file is written with `O_NOFOLLOW`, so a link planted at the destination
  cannot redirect the write out of `.agentbox/`.
- The copy writes `.agentbox/.gitignore` with `*`, which keeps `.agentbox/` out
  of git whatever the repo's own `.gitignore` says. An existing `.gitignore`
  there is kept as the user wrote it.
- A project counts as initialized when `.agentbox/` holds a core compose file
  and the Dockerfile. It checks presence, not version: an old `core.v*` still
  counts, and so does a name with no version. Presets and `local.yml` are
  optional, so an empty directory or one with only `local.yml` is seeded again.

## Versions

- Each managed file carries a version in its name (`core.vN.yml`, `go.vN.yml`,
  `Dockerfile.vN.agentbox`). The bump rule is delivery, not pure compatibility:
  **bump a file's version whenever its change must reach the user** - a
  breaking change to the sandbox contract, or a backward-compatible one we
  still want adopted (a security hardening). A purely cosmetic edit keeps the
  same name and no version. The one irreducible discipline is judging whether a
  change must be delivered - when unsure, bump.
- The binary embeds exactly one set of versions, so a project's `.agentbox/`
  and the binary are one coupled unit: the binary cannot run an older compose,
  because runtime state it injects (the live project path, the git-protection
  overlay) has no meaning in the old layout.
  [ADR 1](../adr/0001-an-outdated-sandbox-does-not-run.md)
- A file name without a version (`python.yml`, `my-custom.yml`) parses as
  version 0. Such a file is not passed to compose, and a reinit removes it like
  every file that is not kept. `local.yml` is never versioned and never
  checked.
- Detection is per-file: `run` compares every managed file the project has
  against the embedded version; when two versions of one name sit side by side,
  the highest is the one compared. Mandatory files (core, Dockerfile) and any
  preset present are checked; a preset the project lacks is ignored, so a
  preset bump never blocks a project that does not use it. When anything is
  older, `run` refuses to start and points at `agentbox upgrade` - a hard
  block, not a warning, so a mismatched sandbox is never mounted silently. The
  gate compares against the binary, not the skeleton, so a freshly regenerated
  skeleton never masks a stale project.
- A file newer than the binary means the binary is the old one: `run` refuses
  such a project and `init` such a skeleton too, and both point at
  `agentbox self update`. When both are found, the older file wins, since
  `upgrade` is what the user can act on.
- A test that needs the file name of a managed template reads it from the
  embedded templates, so a version bump needs no test edit.

## Upgrade

- `upgrade` is the single delivery channel - it reseeds from the current
  templates, so it carries both breaking and non-breaking changes; only the
  gate's force differs. Without a path it upgrades the current project and
  rebuilds its image. Either way it first writes the global skeleton again from
  the embedded templates, keeping its presets, so edits made to the skeleton by
  hand are lost. With a path it scans that directory (`--depth`, default 1) for
  projects, reseeds each, and drops the shared `agentbox:local` image so every
  project rebuilds on its next run. There is no registry and no auto-update:
  non-breaking changes reach a project only when the user runs `upgrade`;
  breaking ones arrive the same way but the gate makes running it unavoidable.
  `init` applies the same gate to the global skeleton - it refuses to seed a
  project from a stale skeleton and points at `init skeleton --force`, rather
  than mutating global state under the hood.
- Two deliberate consequences. Presets are an install-wide choice, not
  per-project (the skeleton holds one set), so `upgrade` aligns every project
  to the current global set - it can add or drop a preset from a project. And
  the shared `agentbox:local` tag is safe only because the image bakes no
  project content; keep image builds project-independent or the shared tag
  breaks.

## Presets

- The same concept is named differently by audience: "sandbox configuration"
  for the whole, "environment presets" for the Go/Python language components,
  "development tools" in user-facing UI, and `Preset` in code. Each audience
  needs the term that reads clearest to it. Mixing the terms either confuses
  users or muddies the code.
