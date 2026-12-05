package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/aleksey925/agentbox/internal/config"
	"github.com/aleksey925/agentbox/internal/download"
)

const (
	githubOwner    = "aleksey925"
	githubRepoName = "agentbox"
	githubRepo     = githubOwner + "/" + githubRepoName
)

func (a *App) cmdSelfUpdate(args []string) int {
	if hasHelpFlag(args) {
		fmt.Printf(`%s

Usage:
  agentbox self update [version]

Arguments:
  version                           Target version (default: latest)

Examples:
  agentbox self update              Update to latest version
  agentbox self update 1.2.0        Update to version 1.2.0
`, SubcommandDesc("self", "update"))
		return 0
	}

	if code := RejectUnknownFlags(args); code != 0 {
		return code
	}

	if guardHomebrewManaged("upgrade") {
		return 1
	}

	var targetVersion string
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			targetVersion = arg
			break
		}
	}

	if targetVersion == "" {
		fmt.Println("Fetching latest version...")
		tag, err := download.FetchLatestGitHubTag(context.Background(), githubOwner, githubRepoName)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error fetching latest version: %v\n", err)
			return 1
		}
		targetVersion = tag
	}

	targetVersion = strings.TrimPrefix(targetVersion, "v")

	if err := config.ValidateVersion(targetVersion); err != nil {
		fmt.Fprintf(os.Stderr, "Error: invalid version %q\n", targetVersion)
		return 1
	}

	if targetVersion == a.Build.Version {
		fmt.Printf("Already at version %s\n", targetVersion)
		return 0
	}

	fmt.Printf("Updating to version %s...\n", targetVersion)

	execPath, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting executable path: %v\n", err)
		return 1
	}

	execPath, err = filepath.EvalSymlinks(execPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error resolving executable path: %v\n", err)
		return 1
	}

	baseURL := fmt.Sprintf("https://github.com/%s/releases/download/v%s", githubRepo, targetVersion)
	assetName := fmt.Sprintf("agentbox_%s_%s_%s.tar.gz", targetVersion, runtime.GOOS, runtime.GOARCH)
	downloadURL := baseURL + "/" + assetName

	fmt.Printf("Downloading from %s\n", downloadURL)

	tmpDir, err := os.MkdirTemp("", "agentbox-update-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating temp dir: %v\n", err)
		return 1
	}
	defer os.RemoveAll(tmpDir)

	ctx := context.Background()
	checksum, err := download.FetchChecksum(ctx, baseURL+"/checksums.txt", assetName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error fetching checksum: %v\n", err)
		fmt.Fprintf(os.Stderr, "Version %s may not exist for %s/%s\n", targetVersion, runtime.GOOS, runtime.GOARCH)
		return 1
	}

	if err := download.DownloadAndExtractTarGz(ctx, downloadURL, tmpDir, "agentbox", "agentbox", checksum, nil); err != nil {
		fmt.Fprintf(os.Stderr, "Error downloading update: %v\n", err)
		return 1
	}

	newBinaryPath := filepath.Join(tmpDir, "agentbox")

	backupPath := execPath + ".bak"
	if err := os.Rename(execPath, backupPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error backing up current binary: %v\n", err)
		return 1
	}

	if err := copyFile(newBinaryPath, execPath); err != nil {
		_ = os.Rename(backupPath, execPath)
		fmt.Fprintf(os.Stderr, "Error replacing binary: %v\n", err)
		return 1
	}

	_ = os.Remove(backupPath)

	fmt.Printf("Successfully updated to version %s\n", targetVersion)
	return 0
}

func (a *App) cmdSelfUninstall(args []string) int {
	if hasHelpFlag(args) {
		fmt.Printf(`%s

Usage:
  agentbox self uninstall [flags]

Flags:
  --purge                           Also remove ~/.agentbox directory
`, SubcommandDesc("self", "uninstall"))
		return 0
	}

	if code := RejectUnknownFlagsWithAllowed(args, SelfUninstallFlags()); code != 0 {
		return code
	}

	if guardHomebrewManaged("uninstall") {
		return 1
	}

	purge := false
	for _, arg := range args {
		if arg == "--purge" {
			purge = true
		}
	}

	execPath, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting executable path: %v\n", err)
		return 1
	}

	execPath, err = filepath.EvalSymlinks(execPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error resolving executable path: %v\n", err)
		return 1
	}

	fmt.Printf("This will remove: %s\n", execPath)
	if purge {
		home, _ := os.UserHomeDir()
		fmt.Printf("This will also remove: %s\n", filepath.Join(home, ".agentbox"))
	}

	fmt.Print("Continue? [y/N]: ")
	reader := bufio.NewReader(os.Stdin)
	answer, _ := reader.ReadString('\n')
	answer = strings.TrimSpace(strings.ToLower(answer))

	if answer != "y" && answer != "yes" {
		fmt.Println("Aborted")
		return 0
	}

	if purge {
		home, err := os.UserHomeDir()
		if err == nil {
			agentboxDir := filepath.Join(home, ".agentbox")
			if err := os.RemoveAll(agentboxDir); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to remove %s: %v\n", agentboxDir, err)
			} else {
				fmt.Printf("Removed %s\n", agentboxDir)
			}
		}
	}

	if err := os.Remove(execPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error removing binary: %v\n", err)
		return 1
	}

	fmt.Println("agentbox has been uninstalled")
	return 0
}

func (a *App) cmdSelfVersions(args []string) int {
	if hasHelpFlag(args) {
		fmt.Printf(`%s

Usage:
  agentbox self versions
`, SubcommandDesc("self", "versions"))
		return 0
	}

	if code := RejectUnknownFlags(args); code != 0 {
		return code
	}

	versions, err := fetchVersions()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error fetching versions: %v\n", err)
		return 1
	}

	for _, v := range versions {
		fmt.Println(v)
	}
	return 0
}

const (
	releasesTimeout  = 30 * time.Second
	maxReleasesBytes = 1 << 20
)

func fetchVersions() ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), releasesTimeout)
	defer cancel()

	url := fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=30", githubRepo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", download.UserAgent)

	resp, err := download.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch releases: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status %d", resp.StatusCode)
	}

	var releases []struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxReleasesBytes)).Decode(&releases); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	versions := make([]string, 0, len(releases))
	for _, r := range releases {
		versions = append(versions, strings.TrimPrefix(r.TagName, "v"))
	}
	return versions, nil
}

func copyFile(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer srcFile.Close()

	dstFile, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("create destination: %w", err)
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return fmt.Errorf("copy: %w", err)
	}

	if err := dstFile.Chmod(0o755); err != nil {
		return fmt.Errorf("chmod: %w", err)
	}
	return nil
}
