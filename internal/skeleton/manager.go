package skeleton

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/aleksey925/agentbox/internal/config"
)

func isSystemFile(name string) bool {
	if name == ".DS_Store" {
		return true
	}
	if strings.HasPrefix(name, "._") {
		return true
	}
	return false
}

type Manager struct {
	paths *config.Paths
}

func NewManager(paths *config.Paths) *Manager {
	return &Manager{paths: paths}
}

func (m *Manager) CreateSkeleton(presets []string) error {
	if err := os.RemoveAll(m.paths.SkeletonDir); err != nil {
		return fmt.Errorf("remove old skeleton: %w", err)
	}

	if err := os.MkdirAll(m.paths.SkeletonDir, 0o755); err != nil {
		return fmt.Errorf("create skeleton dir: %w", err)
	}

	coreTemplate, err := GetCoreTemplate()
	if err != nil {
		return fmt.Errorf("get core template: %w", err)
	}
	corePath := filepath.Join(m.paths.SkeletonDir, coreTemplate.Filename)
	if writeErr := os.WriteFile(corePath, coreTemplate.Content, 0o644); writeErr != nil {
		return fmt.Errorf("write core template: %w", writeErr)
	}

	for _, preset := range presets {
		presetTemplate, presetErr := GetPresetTemplate(preset)
		if presetErr != nil {
			return fmt.Errorf("get preset template %s: %w", preset, presetErr)
		}
		presetPath := filepath.Join(m.paths.SkeletonDir, presetTemplate.Filename)
		if writeErr := os.WriteFile(presetPath, presetTemplate.Content, 0o644); writeErr != nil {
			return fmt.Errorf("write preset template %s: %w", preset, writeErr)
		}
	}

	dockerfile, err := GetEmbeddedDockerfile()
	if err != nil {
		return fmt.Errorf("get Dockerfile template: %w", err)
	}
	dockerfilePath := filepath.Join(m.paths.SkeletonDir, dockerfile.Filename)
	if writeErr := os.WriteFile(dockerfilePath, dockerfile.Content, 0o644); writeErr != nil {
		return fmt.Errorf("write Dockerfile template: %w", writeErr)
	}

	localContent, err := GetEmbeddedLocalYml()
	if err != nil {
		return fmt.Errorf("get local.yml template: %w", err)
	}
	localPath := filepath.Join(m.paths.SkeletonDir, "local.yml")
	if writeErr := os.WriteFile(localPath, localContent, 0o644); writeErr != nil {
		return fmt.Errorf("write local.yml template: %w", writeErr)
	}

	return nil
}

func (m *Manager) GetEnabledPresets() ([]string, error) {
	entries, err := os.ReadDir(m.paths.SkeletonDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read skeleton dir: %w", err)
	}

	var presets []string
	supportedPresets := make(map[string]bool)
	for _, preset := range SupportedPresets() {
		supportedPresets[preset.TemplateName] = true
	}

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name, _ := ParseTemplateName(e.Name())
		if name != "core" && supportedPresets[name] {
			presets = append(presets, name)
		}
	}

	return presets, nil
}

var preservedFiles = map[string]bool{
	"local.yml":   true,
	".gitignore":  true,
	"masked-dirs": true,
}

func cleanProjectDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read project dir: %w", err)
	}

	for _, e := range entries {
		if preservedFiles[e.Name()] {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("remove %s: %w", e.Name(), err)
		}
	}
	return nil
}

func ensureRealDir(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("inspect %s: %w", path, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return fmt.Errorf("%s exists but is not a real directory, refusing to use it", path)
	}
	return nil
}

func (m *Manager) CopyToProject(projectDir string) ([]string, error) {
	agentboxDir := filepath.Join(projectDir, ".agentbox")

	if err := ensureRealDir(agentboxDir); err != nil {
		return nil, err
	}

	if err := os.MkdirAll(agentboxDir, 0o755); err != nil {
		return nil, fmt.Errorf("create .agentbox dir: %w", err)
	}

	if err := cleanProjectDir(agentboxDir); err != nil {
		return nil, err
	}

	localYmlExists := false
	if _, err := os.Stat(filepath.Join(agentboxDir, "local.yml")); err == nil {
		localYmlExists = true
	}

	entries, err := os.ReadDir(m.paths.SkeletonDir)
	if err != nil {
		return nil, fmt.Errorf("read skeleton dir: %w", err)
	}

	copiedFiles := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || isSystemFile(e.Name()) {
			continue
		}

		if e.Type()&os.ModeSymlink != 0 {
			continue
		}

		if e.Name() == "local.yml" && localYmlExists {
			continue
		}

		srcPath := filepath.Join(m.paths.SkeletonDir, e.Name())
		dstPath := filepath.Join(agentboxDir, e.Name())

		content, err := os.ReadFile(srcPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Name(), err)
		}
		out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|syscall.O_NOFOLLOW, 0o644)
		if err != nil {
			return nil, fmt.Errorf("create %s: %w", e.Name(), err)
		}
		if _, err := out.Write(content); err != nil {
			out.Close()
			return nil, fmt.Errorf("write %s: %w", e.Name(), err)
		}
		if err := out.Close(); err != nil {
			return nil, fmt.Errorf("close %s: %w", e.Name(), err)
		}
		copiedFiles = append(copiedFiles, e.Name())
	}

	gitignorePath := filepath.Join(agentboxDir, ".gitignore")
	if _, err := os.Stat(gitignorePath); os.IsNotExist(err) {
		if err := os.WriteFile(gitignorePath, []byte("*\n"), 0o644); err != nil {
			return nil, fmt.Errorf("write .gitignore: %w", err)
		}
	}

	return copiedFiles, nil
}

func ProjectInitialized(agentboxDir string) bool {
	entries, err := os.ReadDir(agentboxDir)
	if err != nil {
		return false
	}

	hasCore, hasDockerfile := false, false
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name, _ := ParseTemplateName(e.Name())
		switch {
		case name == "core" && (strings.HasSuffix(e.Name(), ".yml") || strings.HasSuffix(e.Name(), ".yaml")):
			hasCore = true
		case name == "Dockerfile":
			hasDockerfile = true
		}
	}

	return hasCore && hasDockerfile
}

type VersionStatus int

const (
	VersionCurrent VersionStatus = iota
	VersionOutdated
	VersionAhead
)

func managedTemplates() ([]Template, error) {
	compose, err := GetEmbeddedComposeTemplates()
	if err != nil {
		return nil, err
	}
	dockerfile, err := GetEmbeddedDockerfile()
	if err != nil {
		return nil, err
	}
	return append(compose, dockerfile), nil
}

func diskVersions(dir string) (map[string]int, error) {
	versions := make(map[string]int)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return versions, nil
		}
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name, v := ParseTemplateName(e.Name())
		if v <= 0 {
			continue
		}
		if cur, ok := versions[name]; !ok || v > cur {
			versions[name] = v
		}
	}
	return versions, nil
}

func CheckVersion(dir string) (VersionStatus, error) {
	templates, err := managedTemplates()
	if err != nil {
		return VersionCurrent, err
	}
	onDisk, err := diskVersions(dir)
	if err != nil {
		return VersionCurrent, err
	}

	status := VersionCurrent
	for _, t := range templates {
		diskV, present := onDisk[t.Name]
		if !present {
			continue
		}
		switch {
		case diskV < t.Version:
			return VersionOutdated, nil
		case diskV > t.Version:
			status = VersionAhead
		}
	}
	return status, nil
}

func HasRealFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !isSystemFile(e.Name()) {
			return true
		}
	}
	return false
}
