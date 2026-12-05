package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type Command struct {
	Name        string
	Description string
	Handler     func(app *App, args []string) int
	Subcommands []Command
	Flags       []Flag
}

type Flag struct {
	Name        string
	Description string
}

func commandTree() []Command {
	return []Command{
		{
			Name:        "init",
			Description: "Initialize sandbox in current directory",
			Handler:     (*App).cmdInit,
			Subcommands: []Command{
				{Name: "skeleton", Description: "(Re)init global sandbox configs", Handler: (*App).cmdInitSkeleton, Flags: []Flag{
					{"-f, --force", "Force reinitialize even if skeleton exists"},
				}},
			},
		},
		{
			Name:        "run",
			Description: "Start sandbox or attach if running",
			Handler:     (*App).cmdRun,
			Flags: []Flag{
				{"--build", "Rebuild image before running (implies --new)"},
				{"--build-no-cache", "Rebuild image without Docker cache (implies --new)"},
				{"--new", "Force a new container even if one is running"},
				{"--container", "Attach to a specific container by name or ID"},
			},
		},
		{
			Name:        "ps",
			Description: "List running sandboxes",
			Handler:     (*App).cmdPs,
			Flags: []Flag{
				{"-a, --all", "Show sandboxes from all projects"},
			},
		},
		{
			Name:        "agent",
			Description: "Manage AI agents",
			Handler:     (*App).cmdAgentStatus,
			Subcommands: []Command{
				{Name: "update", Description: "Update agents to latest version", Handler: (*App).cmdAgentUpdate},
				{Name: "use", Description: "Switch agent to specific version", Handler: (*App).cmdAgentUse},
				{Name: "flags", Description: "Edit flags agents are launched with", Handler: (*App).cmdAgentFlags, Flags: []Flag{
					{"--show", "Print current flags instead of opening editor"},
					{"--path", "Print path to the flags file"},
				}},
			},
		},
		{
			Name:        "self",
			Description: "Update or uninstall agentbox",
			Handler:     nil,
			Subcommands: []Command{
				{Name: "update", Description: "Update to latest or specified version", Handler: (*App).cmdSelfUpdate},
				{Name: "uninstall", Description: "Remove agentbox from system", Handler: (*App).cmdSelfUninstall, Flags: []Flag{
					{"--purge", "Also remove ~/.agentbox directory"},
				}},
				{Name: "versions", Description: "List available versions", Handler: (*App).cmdSelfVersions},
			},
		},
		{
			Name:        "upgrade",
			Description: "Migrate projects to this version's sandbox config",
			Handler:     (*App).cmdUpgrade,
			Flags: []Flag{
				{"--depth", "Directory levels to scan under a given path"},
			},
		},
		{
			Name:        "clean",
			Description: "Remove sandbox files from project",
			Handler:     (*App).cmdClean,
		},
		{
			Name:        "completion",
			Description: "Generate shell completion script",
			Handler:     (*App).cmdCompletion,
		},
		{
			Name:        "help",
			Description: "Show help",
			Handler:     nil,
		},
		{
			Name:        "version",
			Description: "Show version",
			Handler:     nil,
		},
	}
}

func CommandTree() []Command {
	return commandTree()
}

func FindCommand(commands []Command, name string) *Command {
	for i := range commands {
		if commands[i].Name == name {
			return &commands[i]
		}
	}
	return nil
}

func AllCommands() []string {
	tree := commandTree()
	names := make([]string, len(tree))
	for i, cmd := range tree {
		names[i] = cmd.Name
	}
	return names
}

func AllCommandsWithDesc() []Subcommand {
	tree := commandTree()
	subs := make([]Subcommand, len(tree))
	for i, cmd := range tree {
		subs[i] = Subcommand{cmd.Name, cmd.Description}
	}
	return subs
}

type Subcommand struct {
	Name        string
	Description string
}

func CommandFlags() map[string][]string {
	result := make(map[string][]string)
	for _, cmd := range commandTree() {
		result[cmd.Name] = extractFlagNames(cmd.Flags)
	}
	return result
}

func SubcommandFlags(parent, sub string) []string {
	parentCmd := FindCommand(commandTree(), parent)
	if parentCmd == nil {
		return nil
	}
	subCmd := FindCommand(parentCmd.Subcommands, sub)
	if subCmd == nil {
		return nil
	}
	return extractFlagNames(subCmd.Flags)
}

func extractFlagNames(flags []Flag) []string {
	names := make([]string, 0, len(flags)*2)
	for _, f := range flags {
		for part := range strings.SplitSeq(f.Name, ", ") {
			names = append(names, strings.TrimSpace(part))
		}
	}
	return names
}

func InitSubcommands() []string {
	cmd := FindCommand(commandTree(), "init")
	if cmd == nil {
		return nil
	}
	return extractSubcommandNames(cmd.Subcommands)
}

func AgentSubcommands() []string {
	cmd := FindCommand(commandTree(), "agent")
	if cmd == nil {
		return nil
	}
	return extractSubcommandNames(cmd.Subcommands)
}

func SelfSubcommands() []string {
	cmd := FindCommand(commandTree(), "self")
	if cmd == nil {
		return nil
	}
	return extractSubcommandNames(cmd.Subcommands)
}

func SelfUninstallFlags() []string {
	return SubcommandFlags("self", "uninstall")
}

func AgentFlagsFlags() []string {
	return SubcommandFlags("agent", "flags")
}

func AgentFlagsFlagsWithDesc() []Subcommand {
	parentCmd := FindCommand(commandTree(), "agent")
	if parentCmd == nil {
		return nil
	}
	subCmd := FindCommand(parentCmd.Subcommands, "flags")
	if subCmd == nil {
		return nil
	}
	return flagsToSubcommands(subCmd.Flags)
}

func InitSkeletonFlags() []string {
	return SubcommandFlags("init", "skeleton")
}

func InitSkeletonFlagsWithDesc() []Subcommand {
	parentCmd := FindCommand(commandTree(), "init")
	if parentCmd == nil {
		return nil
	}
	subCmd := FindCommand(parentCmd.Subcommands, "skeleton")
	if subCmd == nil {
		return nil
	}
	return flagsToSubcommands(subCmd.Flags)
}

func extractSubcommandNames(subs []Command) []string {
	names := make([]string, len(subs))
	for i, s := range subs {
		names[i] = s.Name
	}
	return names
}

func InitSubcommandsWithDesc() []Subcommand {
	cmd := FindCommand(commandTree(), "init")
	if cmd == nil {
		return nil
	}
	return commandsToSubcommands(cmd.Subcommands)
}

func AgentSubcommandsWithDesc() []Subcommand {
	cmd := FindCommand(commandTree(), "agent")
	if cmd == nil {
		return nil
	}
	return commandsToSubcommands(cmd.Subcommands)
}

func SelfSubcommandsWithDesc() []Subcommand {
	cmd := FindCommand(commandTree(), "self")
	if cmd == nil {
		return nil
	}
	return commandsToSubcommands(cmd.Subcommands)
}

func SelfUninstallFlagsWithDesc() []Subcommand {
	parentCmd := FindCommand(commandTree(), "self")
	if parentCmd == nil {
		return nil
	}
	subCmd := FindCommand(parentCmd.Subcommands, "uninstall")
	if subCmd == nil {
		return nil
	}
	return flagsToSubcommands(subCmd.Flags)
}

func RunFlagsWithDesc() []Subcommand {
	cmd := FindCommand(commandTree(), "run")
	if cmd == nil {
		return nil
	}
	return flagsToSubcommands(cmd.Flags)
}

func PsFlagsWithDesc() []Subcommand {
	cmd := FindCommand(commandTree(), "ps")
	if cmd == nil {
		return nil
	}
	return flagsToSubcommands(cmd.Flags)
}

func UpgradeFlagsWithDesc() []Subcommand {
	cmd := FindCommand(commandTree(), "upgrade")
	if cmd == nil {
		return nil
	}
	return flagsToSubcommands(cmd.Flags)
}

func commandsToSubcommands(cmds []Command) []Subcommand {
	subs := make([]Subcommand, len(cmds))
	for i, c := range cmds {
		subs[i] = Subcommand{c.Name, c.Description}
	}
	return subs
}

func flagsToSubcommands(flags []Flag) []Subcommand {
	var subs []Subcommand
	for _, f := range flags {
		for part := range strings.SplitSeq(f.Name, ", ") {
			name := strings.TrimSpace(part)
			subs = append(subs, Subcommand{name, f.Description})
		}
	}
	return subs
}

func CompletionShells() []string {
	return []string{"bash", "zsh"}
}

func CompletionShellsWithDesc() []Subcommand {
	return []Subcommand{
		{"bash", "Bash shell"},
		{"zsh", "Zsh shell"},
	}
}

func CommandDesc(name string) string {
	cmd := FindCommand(commandTree(), name)
	if cmd == nil {
		return ""
	}
	return cmd.Description
}

func SubcommandDesc(parent, name string) string {
	parentCmd := FindCommand(commandTree(), parent)
	if parentCmd == nil {
		return ""
	}
	subCmd := FindCommand(parentCmd.Subcommands, name)
	if subCmd == nil {
		return ""
	}
	return subCmd.Description
}

func AllSubcommandPaths() [][]string {
	var paths [][]string
	for _, cmd := range commandTree() {
		for _, sub := range cmd.Subcommands {
			path := []string{cmd.Name, sub.Name}
			if cmd.Name == "agent" && sub.Name == "use" {
				path = append(path, "dummy-agent", "1.0.0")
			}
			paths = append(paths, path)
		}
	}
	return paths
}

type UnknownFlagError struct {
	Flag string
}

func (e UnknownFlagError) Error() string {
	return "unknown flag: " + e.Flag
}

func ValidateNoUnknownFlags(args, allowedFlags []string) error {
	allowed := make(map[string]bool)
	for _, f := range allowedFlags {
		allowed[f] = true
	}
	allowed["-h"] = true
	allowed["--help"] = true

	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			if !allowed[arg] {
				return UnknownFlagError{Flag: arg}
			}
		}
	}
	return nil
}

func RejectUnknownFlags(args []string) int {
	return RejectUnknownFlagsWithAllowed(args, nil)
}

func RejectUnknownFlagsWithAllowed(args, allowedFlags []string) int {
	if err := ValidateNoUnknownFlags(args, allowedFlags); err != nil {
		var flagErr UnknownFlagError
		if errors.As(err, &flagErr) {
			fmt.Fprintf(os.Stderr, "Unknown flag: %s\n", flagErr.Flag)
		} else {
			fmt.Fprintf(os.Stderr, "%s\n", err)
		}
		if len(allowedFlags) > 0 {
			fmt.Fprintf(os.Stderr, "Available flags: %s\n", strings.Join(allowedFlags, ", "))
		}
		return 1
	}
	return 0
}
