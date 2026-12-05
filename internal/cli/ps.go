package cli

import (
	"fmt"
	"os"

	"github.com/aleksey925/agentbox/internal/docker"
)

var psAllowedFlags = []string{"-a", "--all"}

func (a *App) cmdPs(args []string) int {
	if hasHelpFlag(args) {
		fmt.Printf(`%s

Usage:
  agentbox ps [flags]

Flags:
  -a, --all                         Show sandboxes from all projects

By default, only sandboxes from the current project are shown.
`, CommandDesc("ps"))
		return 0
	}

	if code := RejectUnknownFlagsWithAllowed(args, psAllowedFlags); code != 0 {
		return code
	}

	showAll := false
	for _, arg := range args {
		if arg == "-a" || arg == "--all" {
			showAll = true
		}
	}

	var projectDir string
	if !showAll {
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return 1
		}
		projectDir = cwd
	}

	containers, err := docker.ListContainers(projectDir, showAll)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	if len(containers) == 0 {
		if showAll {
			fmt.Println("No running sandboxes")
		} else {
			fmt.Println("No running sandboxes in this project")
		}
		return 0
	}

	table := NewTable("CONTAINER ID", "NAME", "STARTED")
	for _, c := range containers {
		table.AddRow(c.ID, c.Name, c.Started)
	}
	table.Render()

	return 0
}
