package docker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var gitExecSurface = []string{"hooks", "config"}

func gitProtectedPaths(projectDir string) ([]string, error) {
	if _, err := os.Lstat(filepath.Join(projectDir, ".git")); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("inspect .git: %w", err)
	}

	commonDir, err := gitCommonDir(projectDir)
	if err != nil {
		return nil, fmt.Errorf("resolve git dir: %w", err)
	}
	return protectedPathsInDir(projectDir, commonDir)
}

func protectedPathsInDir(projectDir, commonDir string) ([]string, error) {
	rel, err := filepath.Rel(projectDir, commonDir)
	if err != nil {
		return nil, nil //nolint:nilerr // a git dir that cannot be related to the project is outside it, so nothing to protect
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, nil
	}
	return gitDirExecSurface(commonDir)
}

func gitDirExecSurface(gitDir string) ([]string, error) {
	paths := make([]string, 0, len(gitExecSurface))
	for _, name := range gitExecSurface {
		p := filepath.Join(gitDir, name)
		if err := ensureProtectable(p, name == "hooks"); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}

	worktrees, err := subdirs(filepath.Join(gitDir, "worktrees"))
	if err != nil {
		return nil, err
	}
	for _, wt := range worktrees {
		p := filepath.Join(wt, "config.worktree")
		if ensureErr := ensureProtectable(p, false); ensureErr != nil {
			return nil, ensureErr
		}
		paths = append(paths, p)
	}

	subs, err := submoduleGitDirs(filepath.Join(gitDir, "modules"))
	if err != nil {
		return nil, err
	}
	for _, sub := range subs {
		subPaths, err := gitDirExecSurface(sub)
		if err != nil {
			return nil, err
		}
		paths = append(paths, subPaths...)
	}
	return paths, nil
}

func submoduleGitDirs(dir string) ([]string, error) {
	dirs, err := subdirs(dir)
	if err != nil {
		return nil, err
	}
	var gitDirs []string
	for _, sub := range dirs {
		if _, err := os.Stat(filepath.Join(sub, "HEAD")); err == nil {
			gitDirs = append(gitDirs, sub)
			continue
		}
		nested, err := submoduleGitDirs(sub)
		if err != nil {
			return nil, err
		}
		gitDirs = append(gitDirs, nested...)
	}
	return gitDirs, nil
}

func subdirs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(dir, e.Name()))
		}
	}
	return dirs, nil
}

func ensureProtectable(path string, isDir bool) error {
	if _, err := os.Lstat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect %s: %w", path, err)
	}
	if isDir {
		if err := os.Mkdir(path, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", path, err)
		}
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func gitCommonDir(projectDir string) (string, error) {
	ctx := context.Background()
	cmd := exec.CommandContext(ctx, "git", "-C", projectDir, "rev-parse", "--git-common-dir")
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", fmt.Errorf("git rev-parse --git-common-dir: %w: %s", err, msg)
		}
		return "", fmt.Errorf("git rev-parse --git-common-dir: %w", err)
	}

	dir := strings.TrimSpace(out.String())
	if dir == "" {
		return "", errors.New("empty git common dir")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(projectDir, dir)
	}
	return filepath.Clean(dir), nil
}

func renderGitProtectionCompose(paths []string) string {
	var b strings.Builder
	b.WriteString("services:\n")
	b.WriteString("  agentbox:\n")
	b.WriteString("    volumes:\n")
	for _, p := range paths {
		b.WriteString("      - type: bind\n")
		fmt.Fprintf(&b, "        source: %q\n", p)
		fmt.Fprintf(&b, "        target: %q\n", p)
		b.WriteString("        read_only: true\n")
	}
	return b.String()
}

func writeGitProtectionFragment(projectDir string) (path string, cleanup func(), err error) {
	noop := func() {}

	paths, err := gitProtectedPaths(projectDir)
	if err != nil {
		return "", noop, err
	}
	if len(paths) == 0 {
		return "", noop, nil
	}

	name, err := writeComposeFragment("agentbox-gitprotect", renderGitProtectionCompose(paths))
	if err != nil {
		return "", noop, err
	}
	return name, func() { os.Remove(name) }, nil
}
