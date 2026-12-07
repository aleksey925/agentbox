package docker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aleksey925/agentbox/internal/maskdirs"
)

const maskVolumePrefix = "agentbox-mask-"

type maskEntry struct {
	sub    string
	target string
	volume string
}

func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}

func projectMaskPrefix(projectDir string) string {
	return maskVolumePrefix + shortHash(projectDir) + "-"
}

func maskVolumeName(projectDir, cleanSub string) string {
	return projectMaskPrefix(projectDir) + shortHash(cleanSub)
}

func validateMaskSub(sub string) (clean string, err error) {
	if filepath.IsAbs(sub) {
		return "", fmt.Errorf("masked path %q must be relative", sub)
	}
	clean = filepath.Clean(filepath.FromSlash(sub))
	if clean == "." || clean == ".." ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("masked path %q must stay inside the project", sub)
	}
	first := clean
	if i := strings.IndexRune(clean, filepath.Separator); i >= 0 {
		first = clean[:i]
	}
	if first == ".agentbox" || first == ".git" {
		return "", fmt.Errorf("masked path %q clashes with the %s mount", sub, first)
	}
	return clean, nil
}

func maskedEntries(projectDir string) ([]maskEntry, error) {
	subs, err := maskdirs.ParseFile(filepath.Join(projectDir, ".agentbox", "masked-dirs"))
	if err != nil {
		return nil, fmt.Errorf("read masked-dirs: %w", err)
	}
	if len(subs) == 0 {
		return nil, nil
	}

	entries := make([]maskEntry, 0, len(subs))
	for _, sub := range subs {
		clean, err := validateMaskSub(sub)
		if err != nil {
			return nil, err
		}
		entries = append(entries, maskEntry{
			sub:    clean,
			target: filepath.Join(projectDir, clean),
			volume: maskVolumeName(projectDir, clean),
		})
	}
	return entries, nil
}

func renderMaskCompose(entries []maskEntry) string {
	targets := make([]string, len(entries))
	for i, e := range entries {
		targets[i] = e.target
	}

	var b strings.Builder
	b.WriteString("services:\n")
	b.WriteString("  agentbox:\n")
	b.WriteString("    volumes:\n")
	for _, e := range entries {
		b.WriteString("      - type: volume\n")
		fmt.Fprintf(&b, "        source: %q\n", e.volume)
		fmt.Fprintf(&b, "        target: %q\n", e.target)
	}
	b.WriteString("    environment:\n")
	fmt.Fprintf(&b, "      - %q\n", "AGENTBOX_MASK_PATHS="+strings.Join(targets, "\n"))

	b.WriteString("volumes:\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "  %q:\n", e.volume)
		fmt.Fprintf(&b, "    name: %q\n", e.volume)
	}
	return b.String()
}

func writeMaskFragment(entries []maskEntry) (path string, cleanup func(), err error) {
	noop := func() {}

	if len(entries) == 0 {
		return "", noop, nil
	}

	name, err := writeComposeFragment("agentbox-mask", renderMaskCompose(entries))
	if err != nil {
		return "", noop, err
	}
	return name, func() { os.Remove(name) }, nil
}

func orphanMaskVolumes(present, keep []string) []string {
	var orphans []string
	for _, name := range present {
		if !slices.Contains(keep, name) {
			orphans = append(orphans, name)
		}
	}
	return orphans
}

func pruneOrphanMaskVolumes(projectDir string, keep []string) error {
	ctx := context.Background()
	prefix := projectMaskPrefix(projectDir)
	lsCmd := exec.CommandContext(ctx, "docker", "volume", "ls",
		"--filter", "name="+prefix, "--format", "{{.Name}}") // #nosec G204 -- prefix is a sha-derived, fixed-charset string
	var out, stderr bytes.Buffer
	lsCmd.Stdout = &out
	lsCmd.Stderr = &stderr
	if err := lsCmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("list mask volumes: %s", msg)
		}
		return fmt.Errorf("list mask volumes: %w", err)
	}

	var present []string
	for line := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			present = append(present, line)
		}
	}

	var errs []error
	for _, name := range orphanMaskVolumes(present, keep) {
		rmCmd := exec.CommandContext(ctx, "docker", "volume", "rm", name) // #nosec G204 -- name comes from docker volume ls filtered by our prefix
		if err := rmCmd.Run(); err != nil {
			errs = append(errs, fmt.Errorf("remove orphan mask volume %s: %w", name, err))
		}
	}
	return errors.Join(errs...)
}
