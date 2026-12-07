package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/aleksey925/agentbox/internal/agents"
	"github.com/aleksey925/agentbox/internal/config"
)

type App struct {
	Build BuildInfo

	paths        *config.Paths
	agentManager *agents.Manager
}

func (a *App) Paths() (*config.Paths, error) {
	if a.paths != nil {
		return a.paths, nil
	}
	var err error
	a.paths, err = config.NewPaths()
	if err != nil {
		return nil, fmt.Errorf("create paths: %w", err)
	}
	return a.paths, nil
}

func (a *App) AgentManager() (*agents.Manager, error) {
	if a.agentManager != nil {
		return a.agentManager, nil
	}
	paths, err := a.Paths()
	if err != nil {
		return nil, err
	}
	a.agentManager, err = agents.NewManager(paths)
	if err != nil {
		return nil, fmt.Errorf("create agent manager: %w", err)
	}
	return a.agentManager, nil
}

func Run(args []string, build BuildInfo) int {
	app := &App{Build: build}
	return app.dispatch(args)
}

func (a *App) dispatch(args []string) int {
	if len(args) == 0 {
		a.printHelp()
		return 0
	}

	cmdName := args[0]
	cmdArgs := args[1:]

	switch cmdName {
	case "-h", "--help":
		a.printHelp()
		return 0
	case "-v", "--version":
		a.printVersion()
		return 0
	}

	cmd := FindCommand(commandTree(), cmdName)
	if cmd == nil {
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", cmdName)
		a.printHelp()
		return 1
	}

	if cmd.Name == "help" {
		a.printHelp()
		return 0
	}
	if cmd.Name == "version" {
		a.printVersion()
		return 0
	}

	return a.executeCommand(cmd, cmdArgs)
}

func (a *App) printVersion() {
	fmt.Println(a.Build.Display())
	warnDuplicateInstalls()
}

func (a *App) executeCommand(cmd *Command, args []string) int {
	if len(cmd.Subcommands) > 0 && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		if sub := FindCommand(cmd.Subcommands, args[0]); sub != nil {
			return a.executeCommand(sub, args[1:])
		}
	}

	if cmd.Handler == nil {
		if hasHelpFlag(args) {
			a.printParentCommandHelp(cmd)
			return 0
		}
		fmt.Fprintf(os.Stderr, "Usage: agentbox %s <command>\n", cmd.Name)
		fmt.Fprintf(os.Stderr, "Run 'agentbox %s --help' for available commands.\n", cmd.Name)
		return 1
	}

	return cmd.Handler(a, args)
}

func (a *App) printParentCommandHelp(cmd *Command) {
	fmt.Printf("%s\n\nUsage:\n  agentbox %s <command>\n\nCommands:\n", cmd.Description, cmd.Name)
	for _, sub := range cmd.Subcommands {
		fmt.Printf("  %-36s%s\n", sub.Name, sub.Description)
	}
	fmt.Printf("\nUse \"agentbox %s <command> --help\" for more information about a command.\n", cmd.Name)
}

func (a *App) printHelp() {
	fmt.Printf(`agentbox %s - CLI tool for running AI agents in Docker sandbox

Usage:
  agentbox <command> [options]

Commands:
`, a.Build.Display())

	for _, cmd := range commandTree() {
		if cmd.Name == "help" || cmd.Name == "version" {
			continue
		}
		fmt.Printf("  %-36s%s\n", cmd.Name, cmd.Description)
	}

	fmt.Print(`
Global Flags:
  -h, --help                        Show help
  -v, --version                     Show version

Use "agentbox <command> --help" for more information about a command.
`)
}
