package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/aleksey925/agentbox/internal/agents"
	"github.com/aleksey925/agentbox/internal/maskdirs"
)

const (
	exitOK       = 0
	exitError    = 1
	exitCanceled = -1
)

func toShellExit(code int) int {
	if code == exitCanceled {
		return exitOK
	}
	return code
}

func hasHelpFlag(args []string) bool {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			return true
		}
	}
	return false
}

func availableAgentsStr() string {
	return strings.Join(agents.AllAgentNames(), ", ")
}

func ensureMaskDirsFile(projectDir string) error {
	path := filepath.Join(projectDir, ".agentbox", "masked-dirs")
	if err := maskdirs.EnsureFile(path, maskdirs.DetectMaskDirs(projectDir)); err != nil {
		return fmt.Errorf("ensure masked-dirs file: %w", err)
	}
	return nil
}

func (a *App) warnStaleLayouts(names []string) {
	manager, err := a.AgentManager()
	if err != nil {
		return
	}
	for _, name := range names {
		if manager.HasCurrentLayout(name) {
			continue
		}
		fmt.Fprintf(os.Stderr,
			"Warning: the %s install is incomplete and may fail to start.\n", name)
		fmt.Fprintf(os.Stderr,
			"Run 'agentbox agent update %s' to reinstall it - that installs the latest version.\n", name)
	}
}

func (a *App) ensureAgentsInstalled() int {
	manager, err := a.AgentManager()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	if manager.HasInstalledAgents() {
		return 0
	}

	fmt.Println()
	fmt.Println("No agents installed. Downloading all agents...")

	results, err := manager.Update(nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error updating agents: %v\n", err)
		return 1
	}

	fmt.Println()
	var failedCount int
	for _, result := range results {
		if result.Error != nil {
			fmt.Fprintf(os.Stderr, "  %s: error - %v\n", result.Agent, result.Error)
			failedCount++
		} else {
			fmt.Printf("  %s: %s installed\n", result.Agent, result.Version)
		}
	}

	if failedCount > 0 {
		fmt.Fprintf(os.Stderr, "\nWarning: %d agent(s) failed to download\n", failedCount)
	}

	fmt.Println()
	return 0
}

func ensureAgentConfigs() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("get home dir: %w", err)
	}

	claudeSandboxJSON := filepath.Join(home, ".claude.sandbox.json")
	if _, err := os.Stat(claudeSandboxJSON); os.IsNotExist(err) {
		if err := os.WriteFile(claudeSandboxJSON, []byte("{}"), 0o644); err != nil {
			return fmt.Errorf("write claude.sandbox.json: %w", err)
		}
	}

	gitconfig := filepath.Join(home, ".gitconfig")
	if _, err := os.Stat(gitconfig); os.IsNotExist(err) {
		if err := os.WriteFile(gitconfig, []byte{}, 0o644); err != nil {
			return fmt.Errorf("write .gitconfig: %w", err)
		}
	}

	for _, dirName := range agents.AgentConfigDirs() {
		dir := filepath.Join(home, dirName)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create dir %s: %w", dir, err)
		}
	}

	return nil
}
