# agentbox

CLI that runs AI coding agents inside an isolated Docker sandbox. It targets
developers who want an agent to act without approving every step, because the
container blocks access to anything outside the project. Written in Go.

## Layout

```
cmd/agentbox/                  the binary, package main
internal/cli/                  the command tree, handlers, help, completions
internal/skeleton/             the skeleton, its copy into a project, the version gate
internal/skeleton/templates/   the Dockerfile and compose templates, embedded in the binary
internal/docker/               docker compose run and build, the git and masking overlays
internal/agents/               per-agent download and install, versions, the stale check
internal/download/             fetching, checksum checks and safe extraction of archives
internal/agentflags/           the agent launch-flags file
internal/maskdirs/             the masked-dirs file and its detection
internal/config/               paths under ~/.agentbox, version validation
.agentbox/                     this project's own sandbox, a copy of the skeleton
vendor/                        dependencies, not committed, written by `make deps`
docs/design/                   how each part works and the rules it keeps
docs/adr/                      decisions, with the rejected options
docs/quirks.md                 facts about Docker, git, Go and the agents
docs/plans/                    plans of past and current work
```

## Rules

These hold everywhere. The rules of each part, and the reasons, are in the doc
the link names.

- Go 1.25, module `github.com/aleksey925/agentbox`.
- The Go code has no comments, apart from tool directives (`//go:`, `//nolint`,
  `#nosec`) and the `arrange`, `act`, `assert` markers of a test; the templates
  and config files keep theirs. A reason that must survive goes into the doc it
  belongs to.
- Every command, subcommand and flag is one node of the command tree; the
  router, help, completions and flag checks are derived from it, never written
  by hand. [cli](docs/design/cli.md#command-tree)
- Handlers get shared resources (paths, the agent manager) from accessor
  methods on the App, which build each one once; they never build them
  directly. [cli](docs/design/cli.md#resources)
- The CLI surface follows one set of conventions: flag forms, command and
  handler names, exit code 0 or 1, errors to stderr, the help layout.
  [cli](docs/design/cli.md#surface-conventions)
- The skeleton `~/.agentbox/skeleton/` is the one source of static sandbox
  config, and a project's `.agentbox/` is a plain copy of it, never a merge.
  `local.yml` is never overwritten, and config that depends on the launch is
  generated live. [skeleton](docs/design/skeleton.md#skeleton)
- A template change that must reach users bumps the version in the file name;
  when unsure, bump. `run` refuses a project with a file older than the binary
  and points at `agentbox upgrade`, or newer and points at
  `agentbox self update`. [skeleton](docs/design/skeleton.md#versions)
- Values that vary per user or per project are resolved on each launch and
  never baked into the image, which is shared by all projects as
  `agentbox:local`. [sandbox](docs/design/sandbox.md#resolved-on-each-launch)
- The agent can never write the sandbox's own config: `.agentbox/` and the git
  exec surface (`.git/hooks`, `.git/config` and the nested ones) are mounted
  read-only. A git dir outside the project is not mounted and needs nothing; a
  `.git` that cannot be resolved aborts the launch.
  [sandbox](docs/design/sandbox.md#sandbox-config-is-read-only)
- The agent has passwordless sudo; the boundary is the container's capability
  set, which drops `NET_RAW` and `MKNOD` on top of Docker's defaults. A project
  that needs one back adds it in its own `local.yml`.
  [sandbox](docs/design/sandbox.md#container-capabilities)
- Tool caches are named volumes shared by the sandboxes, never a bind mount of
  the host's cache. A project that wants the host cache mounts it in its own
  `local.yml`. [sandbox](docs/design/sandbox.md#caches)
- A download is checked against the vendor's SHA-256 wherever one is published
  for that asset, and a missing entry in a checksums file is an error. A whole
  archive is extracted only through an `os.Root`; a single binary is written
  under a fixed name. [download](docs/design/download.md)
- The terms: "sandbox configuration" for the whole, "environment presets" for
  the language parts, "development tools" in the UI, `Preset` in code.
  [skeleton](docs/design/skeleton.md#presets)

## Docs

One kind of knowledge per place:

- `docs/design/` - how a part works and the rules it keeps, with the reasons.
  Kept current: a change in behavior updates its doc in the same change.
- `docs/adr/` - one question per file: its current decision and the rejected
  options. Write one only for a decision that is costly to reverse or shapes
  more than one part; a smaller choice stays in the doc of its part, with what
  was tried. First look for an ADR on the same question and edit it in place:
  the old decision goes to the rejected options with the reason it was dropped.
  So does any option that was built or tested, marked `(tried)`, with what the
  trial showed. The file name names the question and never changes, and the
  rule the ADR backs links to it. When the question is gone, delete the file.
- `docs/quirks.md` - facts about Docker, git, Go and the agents, found by
  hitting them. A rule cites a fact in a few words, and the fact is written
  there once.
- `docs/plans/` - plans of past and current work. A plan describes the code at
  the time it was written, not the code today.

Before changing a part, read its doc:

- the command tree, routing, help, completions, exit codes, what `init`, `run`,
  `agent`, `upgrade` and `self` do: [cli](docs/design/cli.md)
- the skeleton, copying into `.agentbox/`, `local.yml`, template versions, the
  version gate, `upgrade`, presets: [skeleton](docs/design/skeleton.md)
- read-only mounts, the git exec surface, capabilities, sudo, launch flags and
  the agent wrappers, the project path, compose files and overlays, volumes and
  caches: [sandbox](docs/design/sandbox.md)
- `masked-dirs`, mask volumes, `AGENTBOX_MASK_PATHS`, their cleanup, why
  `vendor/` is not masked: [masking](docs/design/masking.md)
- agent installs, `current`, the codex package and its link, the opencode
  service and its config, stale installs: [agents](docs/design/agents.md)
- checksums, size caps, archive extraction, `os.Root`, symlinks, `self update`:
  [download](docs/design/download.md)
- why something is built the way it is: [`docs/adr/`](docs/adr/)
- a strange Docker, git, Go or agent behavior:
  [`docs/quirks.md`](docs/quirks.md)

## Commands

Toolchain versions come from `mise.toml`, go dependencies are vendored:
`mise install && make deps`.

```
make build      build the binary into dist/
make install    build and install the binary to ~/.local/bin
make test       tests
make race       tests with the race detector
make cover      tests with a coverage report
make lint       every pre-commit hook, through prek
make deps       tidy and vendor go dependencies
make snapshot   a local snapshot release with goreleaser
make clean      remove dist/ and the coverage files
```
