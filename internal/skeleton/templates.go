package skeleton

import (
	"embed"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed templates/compose/*.yml templates/*.agentbox templates/local.yml
var embeddedTemplates embed.FS

type Template struct {
	Name     string
	Version  int
	Content  []byte
	Filename string
}

var versionRegex = regexp.MustCompile(`^(.+)\.v(\d+)\.(.+)$`)

func ParseTemplateName(filename string) (name string, version int) {
	if filename == "local.yml" {
		return "local", -1
	}

	matches := versionRegex.FindStringSubmatch(filename)
	if matches == nil {
		ext := filepath.Ext(filename)
		return strings.TrimSuffix(filename, ext), 0
	}

	name = matches[1]
	version, _ = strconv.Atoi(matches[2])
	return name, version
}

func IsManagedComposeFile(filename string) bool {
	if !strings.HasSuffix(filename, ".yml") && !strings.HasSuffix(filename, ".yaml") {
		return false
	}
	_, version := ParseTemplateName(filename)
	return version != 0
}

func FormatTemplateFilename(name string, version int, ext string) string {
	if version <= 0 {
		return name + ext
	}
	return fmt.Sprintf("%s.v%d%s", name, version, ext)
}

func GetEmbeddedComposeTemplates() ([]Template, error) {
	entries, err := embeddedTemplates.ReadDir("templates/compose")
	if err != nil {
		return nil, fmt.Errorf("read templates/compose: %w", err)
	}

	templates := make([]Template, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}

		content, err := embeddedTemplates.ReadFile("templates/compose/" + e.Name())
		if err != nil {
			return nil, fmt.Errorf("read template %s: %w", e.Name(), err)
		}

		name, version := ParseTemplateName(e.Name())
		templates = append(templates, Template{
			Name:     name,
			Version:  version,
			Content:  content,
			Filename: e.Name(),
		})
	}

	return templates, nil
}

func GetEmbeddedDockerfile() (Template, error) {
	entries, err := embeddedTemplates.ReadDir("templates")
	if err != nil {
		return Template{}, fmt.Errorf("read templates: %w", err)
	}

	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".agentbox") {
			content, err := embeddedTemplates.ReadFile("templates/" + e.Name())
			if err != nil {
				return Template{}, fmt.Errorf("read Dockerfile template: %w", err)
			}

			name, version := ParseTemplateName(e.Name())
			return Template{
				Name:     name,
				Version:  version,
				Content:  content,
				Filename: e.Name(),
			}, nil
		}
	}

	return Template{}, errors.New("dockerfile template not found")
}

func GetEmbeddedLocalYml() ([]byte, error) {
	content, err := embeddedTemplates.ReadFile("templates/local.yml")
	if err != nil {
		return nil, fmt.Errorf("read local.yml template: %w", err)
	}
	return content, nil
}

func GetCoreTemplate() (Template, error) {
	templates, err := GetEmbeddedComposeTemplates()
	if err != nil {
		return Template{}, err
	}

	for _, t := range templates {
		if t.Name == "core" {
			return t, nil
		}
	}

	return Template{}, errors.New("core template not found")
}

func GetPresetTemplate(presetTemplate string) (Template, error) {
	templates, err := GetEmbeddedComposeTemplates()
	if err != nil {
		return Template{}, err
	}

	for _, t := range templates {
		if t.Name == presetTemplate {
			return t, nil
		}
	}

	return Template{}, fmt.Errorf("template %s not found", presetTemplate)
}

func SortComposeFiles(files []string) {
	sort.Slice(files, func(i, j int) bool {
		nameI := filepath.Base(files[i])
		nameJ := filepath.Base(files[j])

		iIsCore := strings.HasPrefix(nameI, "core.")
		jIsCore := strings.HasPrefix(nameJ, "core.")

		if iIsCore && !jIsCore {
			return true
		}
		if jIsCore && !iIsCore {
			return false
		}
		if nameI == "local.yml" {
			return false
		}
		if nameJ == "local.yml" {
			return true
		}
		return nameI < nameJ
	})
}
