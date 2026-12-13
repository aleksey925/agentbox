package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/aleksey925/agentbox/internal/agents"
	"github.com/aleksey925/agentbox/internal/config"
	"github.com/aleksey925/agentbox/internal/skeleton"
	"github.com/charmbracelet/huh"
)

func (a *App) cmdInit(args []string) int {
	if hasHelpFlag(args) {
		fmt.Printf(`%s

Usage:
  agentbox init [command]

Commands:
  skeleton                          %s

Copies sandbox configurations into the project.

Files created:
  - .agentbox/core.v*.yml           Core Docker Compose configuration
  - .agentbox/<preset>.v*.yml       Environment preset configurations (Go, Python)
  - .agentbox/Dockerfile.v*.agentbox Dockerfile for the sandbox
  - .agentbox/local.yml             Project-specific overrides (not overwritten)
  - mise.toml (if not exists)       Tool versions configuration

On first run, you'll set up the base sandbox configuration.
Run 'agentbox init skeleton --force' to reconfigure.

Use "agentbox init skeleton --help" for more information.
`, CommandDesc("init"), SubcommandDesc("init", "skeleton"))
		return 0
	}

	if code := RejectUnknownFlags(args); code != 0 {
		return code
	}

	code := a.doInit()
	if code == exitOK {
		a.warnStaleLayouts(agents.AllAgentNames())
	}
	return toShellExit(code)
}

func (a *App) cmdInitSkeleton(args []string) int {
	if hasHelpFlag(args) {
		fmt.Printf(`%s

Usage:
  agentbox init skeleton [flags]

Flags:
  -f, --force                       Force reinitialize even if skeleton exists

Reinitializes the base sandbox configuration (~/.agentbox/skeleton/).
This configuration is used for project initialization with 'agentbox init'.

Use this to:
  - Change enabled presets (Go, Python)
  - Reset to defaults

Without --force, skeleton will only be initialized if it doesn't exist.
With --force, existing skeleton is deleted and recreated after confirmation.
`, SubcommandDesc("init", "skeleton"))
		return 0
	}

	if code := RejectUnknownFlagsWithAllowed(args, InitSkeletonFlags()); code != 0 {
		return code
	}

	force := false
	for _, arg := range args {
		if arg == "-f" || arg == "--force" {
			force = true
		}
	}

	paths, err := a.Paths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	manager := skeleton.NewManager(paths)

	previousPresets, _ := manager.GetEnabledPresets()

	if skeleton.HasRealFiles(paths.SkeletonDir) && !force {
		fmt.Println("Skeleton already exists at ~/.agentbox/skeleton/")
		fmt.Println("Use --force to recreate it, or remove/move manually.")
		return 1
	}

	selectedPresets, canceled := a.selectPresets(paths.HomeDir, previousPresets)
	if canceled {
		fmt.Println("Canceled")
		return 0
	}

	if err := manager.CreateSkeleton(selectedPresets); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating skeleton: %v\n", err)
		return 1
	}

	fmt.Println()
	if force {
		fmt.Println("Recreated ~/.agentbox/skeleton/")
	} else {
		fmt.Println("Created ~/.agentbox/skeleton/")
	}

	return 0
}

func (a *App) doInit() int {
	paths, err := a.Paths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	if err = paths.EnsureDirs(); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating directories: %v\n", err)
		return 1
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	manager := skeleton.NewManager(paths)

	if code := a.ensureSkeletonReady(paths, manager); code != exitOK {
		return code
	}

	agentboxDir := filepath.Join(cwd, ".agentbox")
	if skeleton.ProjectInitialized(agentboxDir) {
		fmt.Println("Warning: .agentbox/ already exists and will be overwritten (except local.yml)")
		if !a.confirmAction("Continue?") {
			fmt.Println("Aborted")
			return exitCanceled
		}
	}

	localYmlPath := filepath.Join(agentboxDir, "local.yml")
	_, localYmlErr := os.Lstat(localYmlPath)
	keptLocalYml := localYmlErr == nil

	copiedFiles, err := manager.CopyToProject(cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error copying skeleton to project: %v\n", err)
		return 1
	}
	fmt.Println("Created .agentbox/ (from skeleton)")
	for _, name := range copiedFiles {
		fmt.Printf("  %s\n", name)
	}
	if err := ensureMaskDirsFile(cwd); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating masked-dirs file: %v\n", err)
		return 1
	}
	if keptLocalYml {
		fmt.Println("Warning: kept existing .agentbox/local.yml - it adds mounts and")
		fmt.Println("environment to the sandbox; review it if you did not create it.")
	}

	a.createMiseToml(cwd)

	if code := a.ensureAgentsInstalled(); code != exitOK {
		return code
	}

	if err := ensureAgentConfigs(paths); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating agent configs: %v\n", err)
		return 1
	}

	fmt.Println("\nSandbox initialized successfully!")
	fmt.Println("Run 'agentbox run' to start the sandbox.")

	return 0
}

func (a *App) ensureSkeletonReady(paths *config.Paths, manager *skeleton.Manager) int {
	if !paths.SkeletonExists() {
		return a.createInitialSkeleton(paths, manager)
	}

	status, err := skeleton.CheckVersion(paths.SkeletonDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return exitError
	}
	switch status {
	case skeleton.VersionCurrent:
		return exitOK
	case skeleton.VersionOutdated:
		fmt.Fprintln(os.Stderr, "Error: the global skeleton is older than this agentbox.")
		fmt.Fprintln(os.Stderr, "Run 'agentbox init skeleton --force' to refresh it, then re-run init.")
		return exitError
	case skeleton.VersionAhead:
		fmt.Fprintln(os.Stderr, "Error: the global skeleton is newer than this agentbox.")
		fmt.Fprintln(os.Stderr, "Update agentbox with 'agentbox self update'.")
		return exitError
	}
	return exitOK
}

func (a *App) createInitialSkeleton(paths *config.Paths, manager *skeleton.Manager) int {
	fmt.Println("No skeleton found. Let's set it up...")
	fmt.Println()
	fmt.Println("Detecting environment...")
	fmt.Println()

	selectedPresets, canceled := a.selectPresets(paths.HomeDir, nil)
	if canceled {
		fmt.Println("Canceled")
		return exitCanceled
	}

	if err := manager.CreateSkeleton(selectedPresets); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating skeleton: %v\n", err)
		return 1
	}

	fmt.Println()
	fmt.Println("Created ~/.agentbox/skeleton/")
	return 0
}

type presetSelectState struct {
	detections  []skeleton.DetectionResult
	names       map[string]string
	labels      map[string]string
	selectedSet map[string]bool
}

func newPresetSelectState(homeDir string, preSelected []string) *presetSelectState {
	detections := skeleton.DetectPresets(homeDir)
	preSelectedSet := sliceToSet(preSelected)

	state := &presetSelectState{
		detections:  detections,
		names:       make(map[string]string),
		labels:      make(map[string]string),
		selectedSet: make(map[string]bool),
	}

	for _, det := range detections {
		state.names[det.Preset.TemplateName] = det.Preset.Name
		state.labels[det.Preset.TemplateName] = buildLabel(det, preSelectedSet)
		state.selectedSet[det.Preset.TemplateName] = shouldSelect(det, preSelectedSet)
	}

	return state
}

func buildLabel(det skeleton.DetectionResult, preSelectedSet map[string]bool) string {
	label := det.Preset.Name
	if preSelectedSet[det.Preset.TemplateName] {
		label += " (current)"
	} else if det.Detected && det.Reason != "" {
		label += fmt.Sprintf(" (detected: %s)", det.Reason)
	}
	return label
}

func shouldSelect(det skeleton.DetectionResult, preSelectedSet map[string]bool) bool {
	if len(preSelectedSet) > 0 {
		return preSelectedSet[det.Preset.TemplateName]
	}
	return det.Detected
}

func (s *presetSelectState) buildOptions() []huh.Option[string] {
	options := make([]huh.Option[string], 0, len(s.detections))

	for _, det := range s.detections {
		if s.selectedSet[det.Preset.TemplateName] {
			opt := huh.NewOption(s.labels[det.Preset.TemplateName], det.Preset.TemplateName).Selected(true)
			options = append(options, opt)
		}
	}
	for _, det := range s.detections {
		if !s.selectedSet[det.Preset.TemplateName] {
			opt := huh.NewOption(s.labels[det.Preset.TemplateName], det.Preset.TemplateName)
			options = append(options, opt)
		}
	}
	return options
}

func (s *presetSelectState) updateSelection(selected []string) {
	s.selectedSet = sliceToSet(selected)
}

func (s *presetSelectState) printSelection(selected []string) {
	fmt.Println()
	if len(selected) == 0 {
		fmt.Println("No presets enabled.")
	} else {
		fmt.Println("Enabled presets:")
		for _, preset := range selected {
			fmt.Printf("  - %s\n", s.names[preset])
		}
	}
	fmt.Println()
}

func (a *App) selectPresets(homeDir string, preSelected []string) ([]string, bool) {
	state := newPresetSelectState(homeDir, preSelected)

	for {
		var selected []string
		err := huh.NewMultiSelect[string]().
			Title("Configure sandbox").
			Description("Select your development tools - sandbox will mount their caches and configs").
			Options(state.buildOptions()...).
			Value(&selected).
			Run()

		if err != nil {
			return nil, true
		}

		state.updateSelection(selected)

		var confirm bool
		err = huh.NewConfirm().
			Title("Continue with this selection?").
			Affirmative("Yes, continue").
			Negative("No, edit selection").
			Value(&confirm).
			Run()

		if err != nil {
			return nil, true
		}

		if confirm {
			state.printSelection(selected)
			return selected, false
		}
	}
}

func sliceToSet(slice []string) map[string]bool {
	set := make(map[string]bool)
	for _, s := range slice {
		set[s] = true
	}
	return set
}

func (a *App) confirmAction(prompt string) bool {
	fmt.Printf("%s [Y/n] ", prompt)
	reader := bufio.NewReader(os.Stdin)
	answer, err := reader.ReadString('\n')
	if err != nil {
		return false
	}
	answer = strings.TrimSpace(strings.ToLower(answer))
	return answer == "" || answer == "y" || answer == "yes"
}

func (a *App) createMiseToml(cwd string) {
	misePath := filepath.Join(cwd, "mise.toml")
	if _, err := os.Stat(misePath); os.IsNotExist(err) {
		if err := createMiseTomlIfNotExists(cwd); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not create mise.toml: %v\n", err)
		} else {
			fmt.Println("  Created: mise.toml")
		}
	}
}

func createMiseTomlIfNotExists(projectDir string) error {
	misePath := filepath.Join(projectDir, "mise.toml")

	if _, err := os.Stat(misePath); err == nil {
		return nil
	}

	if err := os.WriteFile(misePath, []byte{}, 0o644); err != nil {
		return fmt.Errorf("write mise.toml: %w", err)
	}
	return nil
}
