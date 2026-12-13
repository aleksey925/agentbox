# CLI

How the command line is defined, routed and kept uniform, and what the commands
do beyond their help text.

## Command tree

- A single declarative command tree is the source of truth for every command,
  subcommand, and flag. The router, help text, shell completions, and flag
  validation are all derived from it: adding a command means adding one node to
  the tree plus its handler, never wiring the router, help, or completions by
  hand. A node with no default action is how a command declares that it
  requires a subcommand, and a handler rejects unknown flags using the flag
  list the tree already holds. This keeps the CLI surface from drifting. With
  one definition, help, completions, and validation can never disagree with the
  commands that actually exist.
- The tree lives in `commandTree()` in `internal/cli/commands_meta.go`. It is a
  function, not a package variable, because the handlers it names reference the
  metadata functions built on it, and a variable would form an initialization
  cycle.
- A subcommand is matched before the help flag, so `agent update --help` shows
  the help of `agent update`, not of `agent`.
- `help` and `version` have no handler in the tree: the dispatcher handles them
  itself, and help lists them under the global flags, not among the commands.
  `version` also warns when several agentbox binaries are on `PATH`, because
  which one runs then depends on `PATH` order.
- The bash and zsh completions are generated from the tree, and tests check
  that every command, subcommand, flag, agent name and shell in the tree is in
  both scripts. A zsh description is single-quoted with its own quotes escaped,
  so a description like `version's config` cannot break the script the shell
  evals.

## Resources

- Shared resources - filesystem paths, the agent manager, and the like - are
  obtained through accessor methods on the App, which build each one once and
  reuse it across commands. Handlers never construct these directly. A single
  invocation can pass through several subcommands. Rebuilding the same resource
  each time wastes work and lets two parts of one run disagree about state; one
  cached instance keeps the run internally consistent.

## Surface conventions

- The CLI is the whole product, so its surface is kept uniform. Flags list the
  short form before the long (`-a, --all`), single dash for single-character
  flags, double dash for multi-character ones, lowercase and hyphen-separated;
  boolean flags take no value, and a flag that takes one receives it
  space-separated (`--output file`). Commands and subcommands are singular
  nouns or verbs (`init skeleton`, `agent update`), and a handler is named
  `cmd` followed by its command path (`agent` runs `cmdAgent`, `agent update`
  runs `cmdAgentUpdate`).
- A command exits 0 on success and 1 on any error; error text goes to stderr,
  normal output to stdout. Generated help aligns descriptions at a fixed
  column, marks required arguments with `<>` and optional ones with `[]`, and
  never lists the help flag itself. A predictable surface is the point of a
  CLI, and auto-generated help only stays consistent if every command follows
  the same rules.
- A prompt the user cancels is not an error: the handler returns
  `exitCanceled`, the steps after it do not run, and the process exits with 0.
- A yes/no confirmation reads end of input or a read error as "no", never as
  "yes".

## init

- `init` asks before it overwrites `.agentbox/` only when the directory holds a
  working config. An empty `.agentbox/` or one with only `local.yml` is not
  something the user would mind reseeding, and the copy keeps `local.yml`
  anyway.
- When `init` keeps an existing `local.yml`, it says so. The file silently adds
  mounts and environment to the sandbox, and in a freshly cloned repo it may
  come from the repo author, not the user.

## run

- `--build` implies `--new`: a container that is already running cannot pick up
  a freshly built image.
- `run` warns about stale agent installs before it chooses between attaching
  and starting a container, so attaching to a container that is already up
  warns too. The install step further down is reached only when a new container
  starts.
- Before a run, the files and directories the core compose file binds from the
  host are created when missing: `~/.claude.sandbox.json`, `~/.gitconfig`,
  `~/.agentbox/opencode/service.json` and the config directory of every agent.
  The host's own `~/.config/opencode/service.json` is created too, because it
  is a mount point ([agents](agents.md#opencode)). Docker creates a missing
  bind source as a directory ([quirks](../quirks.md#docker-and-compose)). The
  sandbox uses its own `~/.claude.sandbox.json`, so it does not conflict with
  the host's `~/.claude.json`.
- A test that reaches the attach path of `run` calls `blockDocker`. Without it
  the test passes only where docker is missing, and `docker exec -it` would
  take over the test process's stdin.

## agent

- The `agent` table compares versions, so an install this binary rejects still
  shows as up to date; the stale-install warning is what tells them apart.
  [agents](agents.md#stale-installs)
- The stale-install warning is advisory: it only reads, never changes an exit
  code, and when the agent manager cannot be built the warning is skipped
  rather than the command refused.
- `agent flags` opens the flags file in `$VISUAL`, then `$EDITOR`, then `vi`.
  The value may carry arguments (`code --wait`).

## upgrade

- `upgrade` refuses to run when the global skeleton is missing. It takes the
  presets from the skeleton, and regenerating the skeleton from nothing would
  silently drop the presets of every project it reseeds.
- Without a path, `upgrade` reseeds the current project and rebuilds its image,
  so it can run right away. With a path, it drops the shared image so each
  project rebuilds on its next run. [skeleton](skeleton.md#upgrade)
- The scan for projects goes down to `--depth` levels. It does not descend into
  a project it found, follow symlinks, or enter hidden directories.

## self

- `self update` and `self uninstall` refuse a binary installed by Homebrew and
  point at the `brew` command instead: changing it outside brew would desync
  brew's state. A binary is Homebrew's when its resolved path has a `/Cellar/`
  segment ([quirks](../quirks.md#homebrew)).
- `self update` verifies the release archive against its checksum
  ([download](download.md#checksums)). It renames the running binary to `.bak`
  before it copies the new one in, and renames it back if the copy fails.
- The binary's version, set with ldflags, is bare semver with no `v`:
  `self update` strips the `v` from the target version and compares the two to
  say the binary is already at that version.
