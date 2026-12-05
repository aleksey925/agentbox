package agents

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"

	"github.com/aleksey925/agentbox/internal/download"
)

const cursorInstallScriptURL = "https://cursor.com/install"

const maxInstallScriptBytes = 1 << 20

var cursorVersionRegex = regexp.MustCompile(`downloads\.cursor\.com/lab/([^/]+)/`)

type CursorAgent struct {
	arch string
}

func NewCursorAgent() (*CursorAgent, error) {
	arch, err := DetectArch()
	if err != nil {
		return nil, fmt.Errorf("detect arch: %w", err)
	}
	return &CursorAgent{arch: arch}, nil
}

func (c *CursorAgent) Name() string {
	return "cursor"
}

func (c *CursorAgent) BinaryName() string {
	return "cursor-agent"
}

func (c *CursorAgent) FetchLatestVersion(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cursorInstallScriptURL, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", download.UserAgent)

	resp, err := download.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch install script: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to fetch install script: %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxInstallScriptBytes))
	if err != nil {
		return "", fmt.Errorf("read install script: %w", err)
	}

	match := cursorVersionRegex.FindStringSubmatch(string(body))
	if match == nil {
		return "", errors.New("version not found in install script")
	}

	return match[1], nil
}

func (c *CursorAgent) Download(ctx context.Context, version, destDir string, progress func(downloaded, total int64)) error {
	assetURL := fmt.Sprintf(
		"https://downloads.cursor.com/lab/%s/linux/%s/agent-cli-package.tar.gz",
		version, c.arch,
	)

	if err := download.DownloadAndExtractTarGzAll(ctx, assetURL, destDir, "", 1, progress); err != nil {
		return fmt.Errorf("cursor: %w", err)
	}
	return nil
}
