package cli

import (
	"fmt"
	"os"
	"path/filepath"
)

func (a *App) cmdClean(args []string) int {
	if hasHelpFlag(args) {
		fmt.Printf(`%s

Usage:
  agentbox clean

This command removes the .agentbox/ directory from the current project.
`, CommandDesc("clean"))
		return 0
	}

	if code := RejectUnknownFlags(args); code != 0 {
		return code
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	fmt.Println("Cleaning agentbox files...")

	agentboxDir := filepath.Join(cwd, ".agentbox")
	if _, err := os.Stat(agentboxDir); os.IsNotExist(err) {
		fmt.Println("No .agentbox/ directory found")
		return 0
	}

	if err := os.RemoveAll(agentboxDir); err != nil {
		fmt.Fprintf(os.Stderr, "Error removing .agentbox/: %v\n", err)
		return 1
	}

	fmt.Println("Removed: .agentbox/")
	fmt.Println("Cleaned successfully")
	return 0
}
