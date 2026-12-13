package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/aleksey925/agentbox/internal/agentflags"
	"github.com/aleksey925/agentbox/internal/agents"
	"github.com/aleksey925/agentbox/internal/docker"
	"github.com/aleksey925/agentbox/internal/skeleton"
)

type runOptions struct {
	build     bool
	noCache   bool
	forceNew  bool
	container string
}

func (a *App) cmdRun(args []string) int {
	if hasHelpFlag(args) {
		fmt.Printf(`%s

Usage:
  agentbox run [flags]

Flags:
  --build                           Rebuild image before running (implies --new)
  --build-no-cache                  Rebuild image without Docker cache (implies --new)
  --new                             Force a new container even if one is running
  --container <name|id>             Attach to a specific container by name or ID

By default run attaches to a running sandbox for this project if one exists,
otherwise it starts a new one.
`, CommandDesc("run"))
		return 0
	}

	if code := RejectUnknownFlagsWithAllowed(args, CommandFlags()["run"]); code != 0 {
		return code
	}

	a.warnStaleLayouts(agents.AllAgentNames())

	opts := a.parseRunFlags(args)

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	if opts.container != "" {
		return a.attachToContainer(opts.container)
	}

	if !opts.forceNew && !opts.build {
		containers, err := docker.ListContainers(cwd, false)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return 1
		}
		if len(containers) > 0 {
			return a.attachToContainer(containers[0].ID)
		}
	}

	return a.startNewContainer(cwd, opts)
}

func (a *App) startNewContainer(cwd string, opts runOptions) int {
	if code := a.ensureProjectReady(cwd); code != exitOK {
		return toShellExit(code)
	}

	if err := docker.EnsureSharedVolumes(); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating shared volumes: %v\n", err)
		return 1
	}

	composeFiles, err := docker.DiscoverComposeFiles(cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error discovering compose files: %v\n", err)
		return 1
	}

	if opts.build {
		fmt.Println("Building Docker image...")
		if err := docker.Build(cwd, composeFiles, opts.noCache); err != nil {
			fmt.Fprintf(os.Stderr, "Error building image: %v\n", err)
			return 1
		}
	}

	fmt.Println("Starting agentbox...")
	if err := docker.Run(cwd, composeFiles); err != nil {
		fmt.Fprintf(os.Stderr, "Error running container: %v\n", err)
		return 1
	}

	return 0
}

func (a *App) parseRunFlags(args []string) runOptions {
	var opts runOptions
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--build":
			opts.build = true
		case "--build-no-cache":
			opts.build = true
			opts.noCache = true
		case "--new":
			opts.forceNew = true
		case "--container":
			if i+1 < len(args) {
				opts.container = args[i+1]
				i++
			}
		}
	}
	return opts
}

func (a *App) attachToContainer(containerID string) int {
	if err := docker.Attach(containerID); err != nil {
		fmt.Fprintf(os.Stderr, "Error attaching to container: %v\n", err)
		return 1
	}
	return 0
}

func (a *App) ensureProjectReady(cwd string) int {
	agentboxDir := filepath.Join(cwd, ".agentbox")
	if !skeleton.ProjectInitialized(agentboxDir) {
		fmt.Println("Warning: not initialized or incomplete, running init first...")
		if code := a.doInit(); code != exitOK {
			return code
		}
		fmt.Println()
	} else if code := checkConfigVersion(agentboxDir); code != exitOK {
		return code
	}

	paths, err := a.Paths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	if err = paths.EnsureDirs(); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating directories: %v\n", err)
		return 1
	}

	if err := agentflags.EnsureFile(paths.FlagsFile()); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating agent flags file: %v\n", err)
		return 1
	}

	if code := a.ensureAgentsInstalled(); code != exitOK {
		return code
	}

	if err := ensureAgentConfigs(paths); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating agent configs: %v\n", err)
		return 1
	}

	return 0
}

func checkConfigVersion(agentboxDir string) int {
	status, err := skeleton.CheckVersion(agentboxDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return exitError
	}

	switch status {
	case skeleton.VersionCurrent:
		return exitOK
	case skeleton.VersionOutdated:
		fmt.Fprintln(os.Stderr, "Error: this project's sandbox config is older than this agentbox.")
		fmt.Fprintln(os.Stderr, "Run 'agentbox upgrade' to migrate it.")
		return exitError
	case skeleton.VersionAhead:
		fmt.Fprintln(os.Stderr, "Error: this project's sandbox config is newer than this agentbox.")
		fmt.Fprintln(os.Stderr, "Update agentbox with 'agentbox self update'.")
		return exitError
	}
	return exitOK
}
