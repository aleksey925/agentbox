package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/aleksey925/agentbox/internal/agentflags"
	"github.com/aleksey925/agentbox/internal/agents"
)

func (a *App) cmdAgent(args []string) int {
	if hasHelpFlag(args) {
		fmt.Printf(`%s

Usage:
  agentbox agent [command]

Commands:
  (none)                            Show agent status (installed vs latest)
  update [agent...]                 Update agents (all or specified)
  use <agent> <version>             Switch agent to specific version
  flags                             Edit flags agents are launched with

Available agents: %s

Examples:
  agentbox agent                    Show status of all agents
  agentbox agent update             Update all agents
  agentbox agent update claude      Update only Claude
  agentbox agent use claude 1.0.0   Switch Claude to version 1.0.0
  agentbox agent flags              Edit agent launch flags

Use "agentbox agent <command> --help" for more information about a command.
`, CommandDesc("agent"), availableAgentsStr())
		return 0
	}

	if code := RejectUnknownFlags(args); code != 0 {
		return code
	}

	manager, err := a.AgentManager()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	a.showAgentStatus(manager)
	a.warnStaleLayouts(agents.AllAgentNames())
	return exitOK
}

func (a *App) showAgentStatus(manager *agents.Manager) {
	fmt.Println("\nFetching agent versions...")
	statuses := manager.GetStatus()

	table := NewTable("Agent", "Installed", "Latest", "Status")

	for _, status := range statuses {
		installed := status.Installed
		if installed == "" {
			installed = "-"
		}

		latest := status.Latest
		if status.Error != nil {
			latest = "error"
		}

		var statusStr string
		switch {
		case status.Error != nil:
			statusStr = "error fetching"
		case installed == "-":
			statusStr = "not installed"
		case status.UpToDate:
			statusStr = "up to date"
		default:
			statusStr = "update available"
		}

		table.AddRow(status.Name, installed, latest, statusStr)
	}

	fmt.Println()
	table.Render()
	fmt.Println()
}

func (a *App) cmdAgentUpdate(args []string) int {
	if hasHelpFlag(args) {
		fmt.Printf(`%s

Usage:
  agentbox agent update [agent...]

Arguments:
  agent                             Agent name(s) to update (optional, all if omitted)

Available agents: %s

Examples:
  agentbox agent update             Update all agents
  agentbox agent update claude      Update only Claude
  agentbox agent update claude copilot  Update Claude and Copilot
`, SubcommandDesc("agent", "update"), availableAgentsStr())
		return 0
	}

	if code := RejectUnknownFlags(args); code != 0 {
		return code
	}

	manager, err := a.AgentManager()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	agentsToUpdate := args

	fmt.Println("Updating agents...")

	results, err := manager.Update(agentsToUpdate)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error updating agents: %v\n", err)
		return 1
	}

	var failed []agents.DownloadResult
	for _, result := range results {
		if result.Error != nil {
			failed = append(failed, result)
		}
	}

	if len(failed) > 0 {
		fmt.Fprintln(os.Stderr)
		for _, result := range failed {
			fmt.Fprintf(os.Stderr, "%s: %v\n", result.Agent, result.Error)
		}
	}

	totalRemoved := 0
	for _, name := range agents.AllAgentNames() {
		removed, _ := manager.Cleanup(name)
		totalRemoved += removed
	}

	if totalRemoved > 0 {
		fmt.Printf("\nCleanup: removed %d old version(s)\n", totalRemoved)
	}

	return 0
}

func (a *App) cmdAgentUse(args []string) int {
	if hasHelpFlag(args) {
		fmt.Printf(`%s

Usage:
  agentbox agent use <agent> <version>

Arguments:
  agent                             Agent name
  version                           Version to switch to

Available agents: %s

Examples:
  agentbox agent use claude 1.0.0
  agentbox agent use copilot 0.5.0
`, SubcommandDesc("agent", "use"), availableAgentsStr())
		return 0
	}

	if code := RejectUnknownFlags(args); code != 0 {
		return code
	}

	if len(args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: agentbox agent use <agent> <version>\n")
		return 1
	}

	manager, err := a.AgentManager()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	agentName := args[0]
	version := args[1]

	if err := manager.SwitchVersion(agentName, version); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	fmt.Printf("%s switched to %s\n", agentName, version)
	a.warnStaleLayouts([]string{agentName})
	return 0
}

var agentFlagsAllowedFlags = []string{"--show", "--path"}

func (a *App) cmdAgentFlags(args []string) int {
	if hasHelpFlag(args) {
		fmt.Printf(`%s

Usage:
  agentbox agent flags [flags]

Flags:
  --show                            Print current flags instead of opening editor
  --path                            Print path to the flags file

Opens the global agent flags file in $VISUAL (falls back to $EDITOR, then vi).
Edits apply to the next agent launch - even inside a running sandbox - with no
image rebuild.

Examples:
  agentbox agent flags              Open the flags file in your editor
  agentbox agent flags --show       Print current flags
  agentbox agent flags --path       Print the flags file path
`, SubcommandDesc("agent", "flags"))
		return 0
	}

	if code := RejectUnknownFlagsWithAllowed(args, agentFlagsAllowedFlags); code != 0 {
		return code
	}

	paths, err := a.Paths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	if err := paths.EnsureDirs(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	flagsFile := paths.FlagsFile()
	if err := agentflags.EnsureFile(flagsFile); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	for _, arg := range args {
		switch arg {
		case "--path":
			fmt.Println(flagsFile)
			return 0
		case "--show":
			content, err := os.ReadFile(flagsFile)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				return 1
			}
			fmt.Print(string(content))
			return 0
		}
	}

	return openInEditor(flagsFile)
}

func openInEditor(path string) int {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}

	parts := strings.Fields(editor)
	if len(parts) == 0 {
		parts = []string{"vi"}
	}
	cmdArgs := make([]string, 0, len(parts))
	cmdArgs = append(cmdArgs, parts[1:]...)
	cmdArgs = append(cmdArgs, path)
	cmd := exec.CommandContext(context.Background(), parts[0], cmdArgs...) // #nosec G204 -- editor comes from user's own env
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error opening editor: %v\n", err)
		return 1
	}
	return 0
}
