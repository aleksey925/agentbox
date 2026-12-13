package cli

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aleksey925/agentbox/internal/agents"
	"github.com/aleksey925/agentbox/internal/config"
	"github.com/aleksey925/agentbox/internal/skeleton"
)

func captureOutput(f func()) string {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	f()

	w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	return buf.String()
}

func captureStderr(f func()) string {
	old := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w

	f()

	w.Close()
	os.Stderr = old

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	return buf.String()
}

func TestHasHelpFlag(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		expected bool
	}{
		{"empty args", []string{}, false},
		{"no help flag", []string{"update", "claude"}, false},
		{"short help flag", []string{"-h"}, true},
		{"long help flag", []string{"--help"}, true},
		{"help in middle", []string{"update", "--help"}, true},
		{"help at end", []string{"update", "claude", "-h"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			result := hasHelpFlag(tt.args)

			// assert
			if result != tt.expected {
				t.Errorf("hasHelpFlag(%v) = %v, want %v", tt.args, result, tt.expected)
			}
		})
	}
}

func TestAgentSubcommandHelp(t *testing.T) {
	tests := []struct {
		name             string
		args             []string
		shouldContain    string
		shouldNotContain string
	}{
		{
			name:             "agent --help shows agent help",
			args:             []string{"agent", "--help"},
			shouldContain:    "agentbox agent [command]",
			shouldNotContain: "",
		},
		{
			name:             "agent update --help shows update help",
			args:             []string{"agent", "update", "--help"},
			shouldContain:    "agentbox agent update",
			shouldNotContain: "agentbox agent [command]",
		},
		{
			name:             "agent use --help shows use help",
			args:             []string{"agent", "use", "--help"},
			shouldContain:    "agentbox agent use <agent> <version>",
			shouldNotContain: "agentbox agent [command]",
		},
		{
			name:             "agent flags --help shows flags help",
			args:             []string{"agent", "flags", "--help"},
			shouldContain:    "agentbox agent flags [flags]",
			shouldNotContain: "agentbox agent [command]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			output := captureOutput(func() {
				Run(tt.args, BuildInfo{Version: "test"})
			})

			// assert
			if !strings.Contains(output, tt.shouldContain) {
				t.Errorf("output should contain %q, got:\n%s", tt.shouldContain, output)
			}
			if tt.shouldNotContain != "" && strings.Contains(output, tt.shouldNotContain) {
				t.Errorf("output should NOT contain %q, got:\n%s", tt.shouldNotContain, output)
			}
		})
	}
}

func TestSelfSubcommandHelp(t *testing.T) {
	tests := []struct {
		name             string
		args             []string
		shouldContain    string
		shouldNotContain string
	}{
		{
			name:             "self update --help shows update help",
			args:             []string{"self", "update", "--help"},
			shouldContain:    "agentbox self update",
			shouldNotContain: "",
		},
		{
			name:             "self uninstall --help shows uninstall help",
			args:             []string{"self", "uninstall", "--help"},
			shouldContain:    "agentbox self uninstall",
			shouldNotContain: "",
		},
		{
			name:             "self versions --help shows versions help",
			args:             []string{"self", "versions", "--help"},
			shouldContain:    "agentbox self versions",
			shouldNotContain: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			output := captureOutput(func() {
				Run(tt.args, BuildInfo{Version: "test"})
			})

			// assert
			if !strings.Contains(output, tt.shouldContain) {
				t.Errorf("output should contain %q, got:\n%s", tt.shouldContain, output)
			}
			if tt.shouldNotContain != "" && strings.Contains(output, tt.shouldNotContain) {
				t.Errorf("output should NOT contain %q, got:\n%s", tt.shouldNotContain, output)
			}
		})
	}
}

func TestParseRunFlags(t *testing.T) {
	app := &App{}

	tests := []struct {
		name string
		args []string
		want runOptions
	}{
		{"no flags", nil, runOptions{}},
		{"build", []string{"--build"}, runOptions{build: true}},
		{"build no cache", []string{"--build-no-cache"}, runOptions{build: true, noCache: true}},
		{"new", []string{"--new"}, runOptions{forceNew: true}},
		{"container", []string{"--container", "abc123"}, runOptions{container: "abc123"}},
		{"container without value", []string{"--container"}, runOptions{}},
		{"combined", []string{"--new", "--container", "box-1"}, runOptions{forceNew: true, container: "box-1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			got := app.parseRunFlags(tt.args)

			// assert
			if got != tt.want {
				t.Errorf("parseRunFlags(%v) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}

func TestUnknownFlagRejection(t *testing.T) {
	app := &App{Build: BuildInfo{Version: "test"}}

	tests := []struct {
		name    string
		command func([]string) int
		args    []string
	}{
		{"ps rejects unknown flag", app.cmdPs, []string{"--unknown"}},
		{"ps rejects unknown short flag", app.cmdPs, []string{"-x"}},
		{"run rejects unknown flag", app.cmdRun, []string{"--unknown"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			var exitCode int
			stderr := captureStderr(func() {
				exitCode = tt.command(tt.args)
			})

			// assert
			if exitCode != 1 {
				t.Errorf("expected exit code 1, got %d", exitCode)
			}
			if !strings.Contains(stderr, "Unknown flag") {
				t.Errorf("expected 'Unknown flag' in stderr, got: %s", stderr)
			}
		})
	}
}

func TestAgentUpdateUnknownFlagRejection(t *testing.T) {
	// act
	var exitCode int
	stderr := captureStderr(func() {
		exitCode = Run([]string{"agent", "update", "--unknown"}, BuildInfo{Version: "test"})
	})

	// assert
	if exitCode != 1 {
		t.Errorf("expected exit code 1, got %d", exitCode)
	}
	if !strings.Contains(stderr, "Unknown flag") {
		t.Errorf("expected 'Unknown flag' in stderr, got: %s", stderr)
	}
}

func TestHelpExitCode(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"init --help", []string{"init", "--help"}},
		{"init skeleton --help", []string{"init", "skeleton", "--help"}},
		{"run --help", []string{"run", "--help"}},
		{"ps --help", []string{"ps", "--help"}},
		{"agent --help", []string{"agent", "--help"}},
		{"agent update --help", []string{"agent", "update", "--help"}},
		{"agent use --help", []string{"agent", "use", "--help"}},
		{"clean --help", []string{"clean", "--help"}},
		{"self update --help", []string{"self", "update", "--help"}},
		{"self uninstall --help", []string{"self", "uninstall", "--help"}},
		{"self versions --help", []string{"self", "versions", "--help"}},
		{"completion --help", []string{"completion", "--help"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			var exitCode int
			captureOutput(func() {
				exitCode = Run(tt.args, BuildInfo{Version: "test"})
			})

			// assert
			if exitCode != 0 {
				t.Errorf("expected exit code 0, got %d", exitCode)
			}
		})
	}
}

func TestBashCompletionContainsAllCommands(t *testing.T) {
	// act
	completion := generateBashCompletion("agentbox")

	// assert
	for _, cmd := range AllCommands() {
		if !strings.Contains(completion, cmd) {
			t.Errorf("bash completion missing command: %s", cmd)
		}
	}
}

func TestBashCompletionContainsAllFlags(t *testing.T) {
	// act
	completion := generateBashCompletion("agentbox")

	// assert
	for cmd, flags := range CommandFlags() {
		for _, flag := range flags {
			if !strings.Contains(completion, flag) {
				t.Errorf("bash completion missing flag %s for command %s", flag, cmd)
			}
		}
	}
}

func TestBashCompletionContainsAllAgentSubcommands(t *testing.T) {
	// act
	completion := generateBashCompletion("agentbox")

	// assert
	for _, sub := range AgentSubcommands() {
		if !strings.Contains(completion, sub) {
			t.Errorf("bash completion missing agent subcommand: %s", sub)
		}
	}
}

func TestBashCompletionContainsAllInitSubcommands(t *testing.T) {
	// act
	completion := generateBashCompletion("agentbox")

	// assert
	for _, sub := range InitSubcommands() {
		if !strings.Contains(completion, sub) {
			t.Errorf("bash completion missing init subcommand: %s", sub)
		}
	}
}

func TestBashCompletionContainsAllSelfSubcommands(t *testing.T) {
	// act
	completion := generateBashCompletion("agentbox")

	// assert
	for _, sub := range SelfSubcommands() {
		if !strings.Contains(completion, sub) {
			t.Errorf("bash completion missing self subcommand: %s", sub)
		}
	}
}

func TestBashCompletionContainsAllSelfUninstallFlags(t *testing.T) {
	// act
	completion := generateBashCompletion("agentbox")

	// assert
	for _, flag := range SelfUninstallFlags() {
		if !strings.Contains(completion, flag) {
			t.Errorf("bash completion missing self uninstall flag: %s", flag)
		}
	}
}

func TestBashCompletionContainsAllAgentFlagsFlags(t *testing.T) {
	// act
	completion := generateBashCompletion("agentbox")

	// assert
	for _, flag := range AgentFlagsFlags() {
		if !strings.Contains(completion, flag) {
			t.Errorf("bash completion missing agent flags flag: %s", flag)
		}
	}
}

func TestBashCompletionContainsAllAgentNames(t *testing.T) {
	// act
	completion := generateBashCompletion("agentbox")

	// assert
	for _, name := range agents.AllAgentNames() {
		if !strings.Contains(completion, name) {
			t.Errorf("bash completion missing agent name: %s", name)
		}
	}
}

func TestBashCompletionContainsAllShells(t *testing.T) {
	// act
	completion := generateBashCompletion("agentbox")

	// assert
	for _, shell := range CompletionShells() {
		if !strings.Contains(completion, shell) {
			t.Errorf("bash completion missing shell: %s", shell)
		}
	}
}

func TestZshCompletionContainsAllCommands(t *testing.T) {
	// act
	completion := generateZshCompletion("agentbox")

	// assert
	for _, cmd := range AllCommands() {
		if !strings.Contains(completion, "'"+cmd+":") {
			t.Errorf("zsh completion missing command: %s", cmd)
		}
	}
}

func TestZshCompletionContainsAllAgentNames(t *testing.T) {
	// act
	completion := generateZshCompletion("agentbox")

	// assert
	for _, name := range agents.AllAgentNames() {
		if !strings.Contains(completion, "'"+name+":") {
			t.Errorf("zsh completion missing agent name: %s", name)
		}
	}
}

func TestZshCompletionContainsAllFlags(t *testing.T) {
	// act
	completion := generateZshCompletion("agentbox")

	// assert
	for cmd, flags := range CommandFlags() {
		for _, flag := range flags {
			if !strings.Contains(completion, "'"+flag+":") {
				t.Errorf("zsh completion missing flag %s for command %s", flag, cmd)
			}
		}
	}
}

func TestZshCompletionContainsAllAgentSubcommands(t *testing.T) {
	// act
	completion := generateZshCompletion("agentbox")

	// assert
	for _, sub := range AgentSubcommands() {
		if !strings.Contains(completion, "'"+sub+":") {
			t.Errorf("zsh completion missing agent subcommand: %s", sub)
		}
	}
}

func TestZshCompletionContainsAllInitSubcommands(t *testing.T) {
	// act
	completion := generateZshCompletion("agentbox")

	// assert
	for _, sub := range InitSubcommands() {
		if !strings.Contains(completion, "'"+sub+":") {
			t.Errorf("zsh completion missing init subcommand: %s", sub)
		}
	}
}

func TestZshCompletionContainsAllSelfSubcommands(t *testing.T) {
	// act
	completion := generateZshCompletion("agentbox")

	// assert
	for _, sub := range SelfSubcommands() {
		if !strings.Contains(completion, "'"+sub+":") {
			t.Errorf("zsh completion missing self subcommand: %s", sub)
		}
	}
}

func TestZshCompletionContainsAllSelfUninstallFlags(t *testing.T) {
	// act
	completion := generateZshCompletion("agentbox")

	// assert
	for _, flag := range SelfUninstallFlags() {
		if !strings.Contains(completion, "'"+flag+":") {
			t.Errorf("zsh completion missing self uninstall flag: %s", flag)
		}
	}
}

func TestZshCompletionContainsAllAgentFlagsFlags(t *testing.T) {
	// act
	completion := generateZshCompletion("agentbox")

	// assert
	for _, flag := range AgentFlagsFlags() {
		if !strings.Contains(completion, "'"+flag+":") {
			t.Errorf("zsh completion missing agent flags flag: %s", flag)
		}
	}
}

func TestZshCompletionContainsAllShells(t *testing.T) {
	// act
	completion := generateZshCompletion("agentbox")

	// assert
	for _, shell := range CompletionShells() {
		if !strings.Contains(completion, "'"+shell+":") {
			t.Errorf("zsh completion missing shell: %s", shell)
		}
	}
}

func TestCliRouterHandlesAllCommands(t *testing.T) {
	// act
	for _, cmd := range AllCommands() {
		exitCode := Run([]string{cmd, "--help"}, BuildInfo{Version: "test"})

		// assert
		if exitCode != 0 {
			t.Errorf("command %s --help returned %d, want 0", cmd, exitCode)
		}
	}
}

func TestAllCommandsRejectUnknownFlags(t *testing.T) {
	commands := []string{"init", "run", "ps", "clean", "upgrade", "agent", "completion"}

	for _, cmd := range commands {
		t.Run(cmd, func(t *testing.T) {
			// act
			var exitCode int
			stderr := captureStderr(func() {
				exitCode = Run([]string{cmd, "--unknown-flag-xyz"}, BuildInfo{Version: "test"})
			})

			// assert
			if exitCode != 1 {
				t.Errorf("%s should reject unknown flag, got exit code %d", cmd, exitCode)
			}
			if !strings.Contains(stderr, "Unknown flag") {
				t.Errorf("%s should print 'Unknown flag', got: %s", cmd, stderr)
			}
		})
	}
}

func TestAllSubcommandsRejectUnknownFlags(t *testing.T) {
	for _, path := range AllSubcommandPaths() {
		testName := strings.Join(path[:2], " ")

		args := make([]string, 0, len(path)+1)
		args = append(args, path[:2]...)
		args = append(args, "--unknown-flag")
		args = append(args, path[2:]...)

		t.Run(testName, func(t *testing.T) {
			// act
			var exitCode int
			stderr := captureStderr(func() {
				exitCode = Run(args, BuildInfo{Version: "test"})
			})

			// assert
			if exitCode != 1 {
				t.Errorf("%s should reject unknown flag, got exit code %d", testName, exitCode)
			}
			if !strings.Contains(stderr, "Unknown flag") {
				t.Errorf("%s should print 'Unknown flag', got: %s", testName, stderr)
			}
		})
	}
}

func TestEnsureAgentConfigs__creates_missing_files_and_dirs(t *testing.T) {
	// arrange
	home := t.TempDir()
	t.Setenv("HOME", home)
	paths, err := config.NewPaths()
	if err != nil {
		t.Fatalf("NewPaths error: %v", err)
	}

	// act
	err = ensureAgentConfigs(paths)

	// assert
	if err != nil {
		t.Fatalf("ensureAgentConfigs error: %v", err)
	}
	want := map[string]string{
		".claude.sandbox.json":            "{}",
		".gitconfig":                      "",
		".agentbox/opencode/service.json": "{\"disabled\": true}\n",
		".config/opencode/service.json":   "{}\n",
	}
	if got := readFiles(t, home, want); !maps.Equal(got, want) {
		t.Errorf("created files = %q, want %q", got, want)
	}
	for _, dirName := range agents.AgentConfigDirs() {
		if info, err := os.Stat(filepath.Join(home, dirName)); err != nil || !info.IsDir() {
			t.Errorf("config dir %s was not created", dirName)
		}
	}
}

func TestEnsureAgentConfigs__file_cannot_be_created__error(t *testing.T) {
	// arrange
	t.Setenv("HOME", t.TempDir())
	paths, err := config.NewPaths()
	if err != nil {
		t.Fatalf("NewPaths error: %v", err)
	}
	if err = paths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs error: %v", err)
	}
	if err = os.WriteFile(filepath.Dir(paths.OpenCodeServiceFile()), nil, 0o600); err != nil {
		t.Fatalf("write blocking file: %v", err)
	}

	// act
	err = ensureAgentConfigs(paths)

	// assert
	if err == nil {
		t.Error("ensureAgentConfigs must fail when a file cannot be created")
	}
}

func TestEnsureAgentConfigs__keeps_existing_files(t *testing.T) {
	// arrange
	home := t.TempDir()
	t.Setenv("HOME", home)
	paths, err := config.NewPaths()
	if err != nil {
		t.Fatalf("NewPaths error: %v", err)
	}
	want := map[string]string{
		".claude.sandbox.json":            "claude",
		".gitconfig":                      "git",
		".agentbox/opencode/service.json": "sandbox service",
		".config/opencode/service.json":   "host service",
	}
	for name, content := range want {
		path := filepath.Join(home, name)
		if err = os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create dir: %v", err)
		}
		if err = os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	// act
	err = ensureAgentConfigs(paths)

	// assert
	if err != nil {
		t.Fatalf("ensureAgentConfigs error: %v", err)
	}
	if got := readFiles(t, home, want); !maps.Equal(got, want) {
		t.Errorf("files = %q, want %q", got, want)
	}
}

func readFiles(t *testing.T, dir string, expected map[string]string) map[string]string {
	t.Helper()

	contents := make(map[string]string, len(expected))
	for name := range expected {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		contents[name] = string(data)
	}
	return contents
}

func TestToShellExit(t *testing.T) {
	tests := []struct {
		name     string
		code     int
		expected int
	}{
		{"exitOK stays 0", exitOK, 0},
		{"exitError stays 1", exitError, 1},
		{"exitCanceled becomes 0", exitCanceled, 0},
		{"other positive codes unchanged", 2, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			result := toShellExit(tt.code)

			// assert
			if result != tt.expected {
				t.Errorf("toShellExit(%d) = %d, want %d", tt.code, result, tt.expected)
			}
		})
	}
}

func TestExitCanceled__stops_execution_chain(t *testing.T) {
	// arrange
	executionLog := []string{}

	mockStep1 := func() int {
		executionLog = append(executionLog, "step1")
		return exitCanceled
	}

	mockStep2 := func() int {
		executionLog = append(executionLog, "step2")
		return exitOK
	}

	// act
	code := mockStep1()
	if code == exitOK {
		mockStep2()
	}

	// assert
	expected := []string{"step1"}
	if !slices.Equal(executionLog, expected) {
		t.Fatalf("executionLog = %v, want %v", executionLog, expected)
	}

	if exitCanceled == exitOK {
		t.Error("exitCanceled must not equal exitOK")
	}
}

func TestCommandDesc(t *testing.T) {
	tests := []struct {
		name     string
		cmd      string
		expected string
	}{
		{"init", "init", "Initialize sandbox in current directory"},
		{"run", "run", "Start sandbox or attach if running"},
		{"nonexistent", "nonexistent", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			result := CommandDesc(tt.cmd)

			// assert
			if result != tt.expected {
				t.Errorf("CommandDesc(%q) = %q, want %q", tt.cmd, result, tt.expected)
			}
		})
	}
}

func TestSubcommandDesc(t *testing.T) {
	tests := []struct {
		name     string
		parent   string
		sub      string
		expected string
	}{
		{"init skeleton", "init", "skeleton", "(Re)init global sandbox configs"},
		{"agent update", "agent", "update", "Update agents to latest version"},
		{"self uninstall", "self", "uninstall", "Remove agentbox from system"},
		{"unknown parent", "unknown", "sub", ""},
		{"nonexistent sub", "init", "nonexistent", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			result := SubcommandDesc(tt.parent, tt.sub)

			// assert
			if result != tt.expected {
				t.Errorf("SubcommandDesc(%q, %q) = %q, want %q", tt.parent, tt.sub, result, tt.expected)
			}
		})
	}
}

func TestCheckConfigVersion(t *testing.T) {
	core, err := skeleton.GetCoreTemplate()
	if err != nil {
		t.Fatal(err)
	}
	df, err := skeleton.GetEmbeddedDockerfile()
	if err != nil {
		t.Fatal(err)
	}
	cv, dv := core.Version, df.Version

	tests := []struct {
		name  string
		files []string
		want  int
	}{
		{name: "current", files: []string{coreFile(cv), dockerfileName(dv)}, want: exitOK},
		{name: "older", files: []string{coreFile(cv - 1), dockerfileName(dv)}, want: exitError},
		{name: "newer", files: []string{coreFile(cv + 1), dockerfileName(dv)}, want: exitError},
		{name: "empty", files: nil, want: exitOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// arrange
			dir := t.TempDir()
			for _, f := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			// act
			got := checkConfigVersion(dir)

			// assert
			if got != tt.want {
				t.Errorf("checkConfigVersion(%v) = %d, want %d", tt.files, got, tt.want)
			}
		})
	}
}

func coreFile(v int) string       { return fmt.Sprintf("core.v%d.yml", v) }
func dockerfileName(v int) string { return fmt.Sprintf("Dockerfile.v%d.agentbox", v) }

func TestParseUpgradeArgs(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantPath  string
		wantDepth int
		wantCode  int
	}{
		{name: "empty", args: nil, wantPath: "", wantDepth: 1, wantCode: exitOK},
		{name: "path_only", args: []string{"/x"}, wantPath: "/x", wantDepth: 1, wantCode: exitOK},
		{name: "depth_then_path", args: []string{"--depth", "2", "/x"}, wantPath: "/x", wantDepth: 2, wantCode: exitOK},
		{name: "path_then_depth", args: []string{"/x", "--depth", "3"}, wantPath: "/x", wantDepth: 3, wantCode: exitOK},
		{name: "depth_no_value", args: []string{"--depth"}, wantCode: exitError},
		{name: "depth_not_int", args: []string{"--depth", "abc"}, wantCode: exitError},
		{name: "depth_zero", args: []string{"--depth", "0"}, wantCode: exitError},
		{name: "depth_without_path", args: []string{"--depth", "2"}, wantCode: exitError},
		{name: "two_paths", args: []string{"/a", "/b"}, wantCode: exitError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// act
			path, depth, code := captureStderrValue(func() (string, int, int) {
				return parseUpgradeArgs(tt.args)
			})

			// assert
			if code != tt.wantCode {
				t.Fatalf("code = %d, want %d", code, tt.wantCode)
			}
			if code == exitOK && (path != tt.wantPath || depth != tt.wantDepth) {
				t.Errorf("parseUpgradeArgs(%v) = (%q, %d), want (%q, %d)", tt.args, path, depth, tt.wantPath, tt.wantDepth)
			}
		})
	}
}

func TestScanProjects(t *testing.T) {
	root := t.TempDir()
	mkProject(t, filepath.Join(root, "direct"))
	mkProject(t, filepath.Join(root, "org", "nested"))

	got := scanProjects(root, 1)
	if len(got) != 1 || got[0] != filepath.Join(root, "direct") {
		t.Errorf("depth 1 = %v, want [%s]", got, filepath.Join(root, "direct"))
	}

	got = scanProjects(root, 2)
	want := []string{filepath.Join(root, "direct"), filepath.Join(root, "org", "nested")}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("depth 2 = %v, want %v", got, want)
	}
}

func mkProject(t *testing.T, dir string) {
	t.Helper()
	agentboxDir := filepath.Join(dir, ".agentbox")
	if err := os.MkdirAll(agentboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	core, err := skeleton.GetCoreTemplate()
	if err != nil {
		t.Fatal(err)
	}
	df, err := skeleton.GetEmbeddedDockerfile()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{core.Filename, df.Filename} {
		if err := os.WriteFile(filepath.Join(agentboxDir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const codexTestVersion = "1.0.0"

func TestCmdAgentUse__warns_about_a_stale_install(t *testing.T) {
	// arrange
	app := appWithCodexInstall(t, "codex")

	// act
	var code int
	stderr := captureStderr(func() {
		captureOutput(func() { code = app.cmdAgentUse([]string{"codex", codexTestVersion}) })
	})

	// assert
	if code != exitOK {
		t.Errorf("cmdAgentUse() = %d, want %d - a stale layout is advice, not a refusal", code, exitOK)
	}
	current, err := os.ReadFile(app.paths.AgentCurrentFile("codex"))
	if err != nil {
		t.Fatalf("read current: %v", err)
	}
	if strings.TrimSpace(string(current)) != codexTestVersion {
		t.Errorf("current = %q, want %s", current, codexTestVersion)
	}
	if !strings.Contains(stderr, "agentbox agent update codex") {
		t.Errorf("stderr must name the remedy, got:\n%s", stderr)
	}
}

func TestCmdAgentUse__silent_on_a_current_install(t *testing.T) {
	// arrange
	app := appWithCodexPackage(t)

	// act
	stderr := captureStderr(func() {
		captureOutput(func() { app.cmdAgentUse([]string{"codex", codexTestVersion}) })
	})

	// assert
	if stderr != "" {
		t.Errorf("stderr must be empty, got:\n%s", stderr)
	}
}

func TestCmdRun__warns_about_a_stale_install_when_attaching(t *testing.T) {
	// arrange
	app := appWithCodexInstall(t, "codex")
	selectCodexVersion(t, app)
	blockDocker(t)

	// act
	stderr := captureStderr(func() {
		captureOutput(func() { app.cmdRun([]string{"--container", "agentbox-absent"}) })
	})

	// assert
	if !strings.Contains(stderr, "agentbox agent update codex") {
		t.Errorf("stderr must name the remedy, got:\n%s", stderr)
	}
}

func TestCmdRun__silent_on_a_current_install(t *testing.T) {
	// arrange
	app := appWithCodexPackage(t)
	selectCodexVersion(t, app)
	blockDocker(t)

	// act
	stderr := captureStderr(func() {
		captureOutput(func() { app.cmdRun([]string{"--container", "agentbox-absent"}) })
	})

	// assert
	if strings.Contains(stderr, "agentbox agent update") {
		t.Errorf("stderr must carry no layout warning, got:\n%s", stderr)
	}
}

func TestCmdInit__warns_about_a_stale_install(t *testing.T) {
	// arrange
	app := appWithCodexInstall(t, "codex")
	selectCodexVersion(t, app)
	seedSkeleton(t, app)
	t.Setenv("HOME", app.paths.HomeDir)
	t.Chdir(t.TempDir())

	// act
	var code int
	stderr := captureStderr(func() {
		captureOutput(func() { code = app.cmdInit(nil) })
	})

	// assert
	if code != exitOK {
		t.Fatalf("cmdInit() = %d, want %d, stderr:\n%s", code, exitOK, stderr)
	}
	if !strings.Contains(stderr, "agentbox agent update codex") {
		t.Errorf("stderr must name the remedy, got:\n%s", stderr)
	}
}

func TestCmdInit__says_nothing_when_init_fails(t *testing.T) {
	// arrange
	app := appWithCodexInstall(t, "codex")
	selectCodexVersion(t, app)
	seedSkeleton(t, app)
	t.Setenv("HOME", app.paths.HomeDir)
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, ".agentbox"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write .agentbox file: %v", err)
	}
	t.Chdir(project)

	// act
	var code int
	stderr := captureStderr(func() {
		captureOutput(func() { code = app.cmdInit(nil) })
	})

	// assert
	if code != exitError {
		t.Fatalf("cmdInit() = %d, want %d", code, exitError)
	}
	if strings.Contains(stderr, "agentbox agent update") {
		t.Errorf("stderr must carry no layout warning, got:\n%s", stderr)
	}
}

func TestWarnStaleLayouts__warns_when_nothing_is_selected(t *testing.T) {
	// arrange
	app := appWithCodexPackage(t)

	// act
	stderr := captureStderr(func() { app.warnStaleLayouts([]string{"codex"}) })

	// assert
	if !strings.Contains(stderr, "agentbox agent update codex") {
		t.Errorf("stderr must name the remedy, got:\n%s", stderr)
	}
}

func TestWarnStaleLayouts__silent_when_the_agent_was_never_installed(t *testing.T) {
	// arrange
	app := appWithCodexInstall(t)
	if err := os.RemoveAll(app.paths.AgentDir("codex")); err != nil {
		t.Fatalf("clear agent dir: %v", err)
	}

	// act
	stderr := captureStderr(func() { app.warnStaleLayouts([]string{"codex"}) })

	// assert
	if stderr != "" {
		t.Errorf("stderr must be empty, got:\n%s", stderr)
	}
}

func TestWarnStaleLayouts__silent_when_the_manager_cannot_be_built(t *testing.T) {
	// arrange
	t.Setenv("HOME", "")
	app := &App{}

	// act
	stderr := captureStderr(func() { app.warnStaleLayouts([]string{"codex"}) })

	// assert
	if stderr != "" {
		t.Errorf("stderr must be empty, got:\n%s", stderr)
	}
}

func TestCmdInit__says_nothing_when_the_user_aborts(t *testing.T) {
	// arrange
	app := appWithCodexInstall(t, "codex")
	selectCodexVersion(t, app)
	seedSkeleton(t, app)
	t.Setenv("HOME", app.paths.HomeDir)
	project := t.TempDir()
	if _, err := skeleton.NewManager(app.paths).CopyToProject(project); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	t.Chdir(project)
	denyConfirm(t)

	// act
	var code int
	stderr := captureStderr(func() {
		captureOutput(func() { code = app.cmdInit(nil) })
	})

	// assert
	if code != exitOK {
		t.Fatalf("cmdInit() = %d, want %d", code, exitOK)
	}
	if strings.Contains(stderr, "agentbox agent update") {
		t.Errorf("stderr must carry no layout warning, got:\n%s", stderr)
	}
}

func TestEnsureAgentsInstalled__says_nothing_about_a_stale_install(t *testing.T) {
	// arrange
	app := appWithCodexInstall(t, "codex")
	selectCodexVersion(t, app)
	manager, err := app.AgentManager()
	if err != nil {
		t.Fatalf("AgentManager() error = %v", err)
	}
	if !manager.HasInstalledAgents() {
		t.Fatal("the fixture must look installed, or the call downloads every agent for real")
	}

	// act
	var code int
	var stderr string
	stdout := captureOutput(func() {
		stderr = captureStderr(func() { code = app.ensureAgentsInstalled() })
	})

	// assert
	if code != exitOK {
		t.Errorf("ensureAgentsInstalled() = %d, want %d", code, exitOK)
	}
	if stdout != "" || stderr != "" {
		t.Errorf("output must be empty, got stdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
}

func appWithCodexInstall(t *testing.T, files ...string) *App {
	t.Helper()

	home := t.TempDir()
	agentboxDir := filepath.Join(home, ".agentbox")
	paths := &config.Paths{
		HomeDir:     home,
		AgentboxDir: agentboxDir,
		BinDir:      filepath.Join(agentboxDir, "bin"),
		SkeletonDir: filepath.Join(agentboxDir, "skeleton"),
	}
	versionDir := paths.AgentVersionDir("codex", codexTestVersion)
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatalf("create version dir: %v", err)
	}
	for _, file := range files {
		path := filepath.Join(versionDir, file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create dir for %s: %v", file, err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o755); err != nil {
			t.Fatalf("write %s: %v", file, err)
		}
	}
	return &App{paths: paths}
}

func appWithCodexPackage(t *testing.T) *App {
	t.Helper()

	app := appWithCodexInstall(t, "bin/codex", "codex-package.json")
	entrypoint := filepath.Join(app.paths.AgentVersionDir("codex", codexTestVersion), "codex")
	if err := os.Symlink("bin/codex", entrypoint); err != nil {
		t.Fatalf("link entrypoint: %v", err)
	}
	return app
}

func blockDocker(t *testing.T) {
	t.Helper()

	t.Setenv("PATH", t.TempDir())
}

func denyConfirm(t *testing.T) {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stdin pipe: %v", err)
	}
	w.Close()
	old := os.Stdin
	os.Stdin = r
	t.Cleanup(func() {
		os.Stdin = old
		r.Close()
	})
}

func seedSkeleton(t *testing.T, app *App) {
	t.Helper()

	if err := app.paths.EnsureDirs(); err != nil {
		t.Fatalf("create agentbox dirs: %v", err)
	}
	if err := skeleton.NewManager(app.paths).CreateSkeleton(nil); err != nil {
		t.Fatalf("create skeleton: %v", err)
	}
}

func selectCodexVersion(t *testing.T, app *App) {
	t.Helper()

	if err := os.WriteFile(app.paths.AgentCurrentFile("codex"), []byte(codexTestVersion+"\n"), 0o644); err != nil {
		t.Fatalf("write current: %v", err)
	}
}

func captureStderrValue(f func() (string, int, int)) (string, int, int) {
	old := os.Stderr
	_, w, _ := os.Pipe()
	os.Stderr = w
	defer func() { os.Stderr = old }()
	p, d, c := f()
	w.Close()
	return p, d, c
}
