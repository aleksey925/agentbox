package agents

import (
	"context"
	"fmt"
	"runtime"
)

const (
	archAMD64 = "amd64"
	archARM64 = "arm64"
	archX64   = "x64"
)

type Agent interface {
	Name() string
	FetchLatestVersion(ctx context.Context) (string, error)
	Download(ctx context.Context, version, destDir string, progress func(downloaded, total int64)) error
	BinaryName() string
}

type installVerifier interface {
	IsInstalled(destDir string) bool
}

type DownloadResult struct {
	Agent   string
	Version string
	Error   error
}

func DetectArch() (string, error) {
	switch runtime.GOARCH {
	case archAMD64:
		return archX64, nil
	case archARM64:
		return archARM64, nil
	default:
		return "", fmt.Errorf("unsupported architecture: %s", runtime.GOARCH)
	}
}

func AllAgentNames() []string {
	return []string{"claude", "copilot", "codex", "cursor", "opencode", "pi", "ralphex"}
}

var agentConfigDirs = map[string][]string{
	"claude":   {".claude"},
	"copilot":  {".copilot"},
	"codex":    {".codex", ".agents"},
	"cursor":   {".cursor"},
	"opencode": {".config/opencode", ".local/share/opencode", ".local/state/opencode"},
	"pi":       {".pi"},
	"ralphex":  {".config/ralphex"},
}

func AgentConfigDirs() []string {
	var dirs []string
	for _, name := range AllAgentNames() {
		dirs = append(dirs, agentConfigDirs[name]...)
	}
	return dirs
}

func SuggestedFlags() map[string]string {
	return map[string]string{
		"claude":   "",
		"copilot":  "",
		"codex":    "",
		"cursor":   "",
		"opencode": "",
		"pi":       "",
		"ralphex":  "",
	}
}

func AgentDescriptions() map[string]string {
	return map[string]string{
		"claude":   "Claude Code by Anthropic",
		"copilot":  "GitHub Copilot",
		"codex":    "OpenAI Codex",
		"cursor":   "Cursor CLI",
		"opencode": "Open Source AI Coding Agent",
		"pi":       "Pi Coding Agent by earendil-works",
		"ralphex":  "Autonomous plan execution tool by umputun",
	}
}
