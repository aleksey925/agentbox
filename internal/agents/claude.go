package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"

	"github.com/aleksey925/agentbox/internal/download"
)

const claudeBucketURL = "https://storage.googleapis.com/claude-code-dist-86c565f3-f756-42ad-8dfa-d59b1c096819/claude-code-releases"

const maxVersionBytes = 1 << 10

const maxManifestBytes = 1 << 20

type ClaudeAgent struct {
	arch string
}

type claudeManifest struct {
	Version   string `json:"version"`
	BuildDate string `json:"buildDate"`
	Platforms map[string]struct {
		Checksum string `json:"checksum"`
	} `json:"platforms"`
}

func NewClaudeAgent() (*ClaudeAgent, error) {
	arch, err := DetectArch()
	if err != nil {
		return nil, fmt.Errorf("detect arch: %w", err)
	}
	return &ClaudeAgent{arch: arch}, nil
}

func (c *ClaudeAgent) Name() string {
	return "claude"
}

func (c *ClaudeAgent) BinaryName() string {
	return "claude"
}

func (c *ClaudeAgent) FetchLatestVersion(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, claudeBucketURL+"/latest", http.NoBody)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	resp, err := download.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch latest version: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to fetch stable version: %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxVersionBytes))
	if err != nil {
		return "", fmt.Errorf("read response body: %w", err)
	}

	return string(body), nil
}

func (c *ClaudeAgent) fetchManifest(ctx context.Context, version string) (*claudeManifest, error) {
	url := fmt.Sprintf("%s/%s/manifest.json", claudeBucketURL, version)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := download.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch manifest: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to fetch manifest: %s", resp.Status)
	}

	var manifest claudeManifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxManifestBytes)).Decode(&manifest); err != nil {
		return nil, fmt.Errorf("decode manifest: %w", err)
	}

	return &manifest, nil
}

func (c *ClaudeAgent) Download(ctx context.Context, version, destDir string, progress func(downloaded, total int64)) error {
	manifest, err := c.fetchManifest(ctx, version)
	if err != nil {
		return fmt.Errorf("fetch manifest: %w", err)
	}

	platform := "linux-" + c.arch
	platformInfo, ok := manifest.Platforms[platform]
	if !ok {
		return fmt.Errorf("platform %s not found in manifest", platform)
	}

	binaryURL := fmt.Sprintf("%s/%s/%s/claude", claudeBucketURL, version, platform)

	if err := download.DownloadBinary(ctx, binaryURL, filepath.Join(destDir, "claude"), platformInfo.Checksum, progress); err != nil {
		return fmt.Errorf("claude: %w", err)
	}
	return nil
}
