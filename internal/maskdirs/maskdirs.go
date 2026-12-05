package maskdirs

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var candidateNames = []string{".venv", "venv", ".tox", "node_modules"}

const fileHeader = `# Project sub-directories to hide from the sandbox.
#
# Each listed directory is replaced inside the container by its own isolated,
# empty Docker volume. The host directory is never mounted and never touched -
# the agent works in its own copy. This hides host-built artifacts that do not
# work in the Linux container (a macOS .venv, a platform node_modules).
#
# Format: one path per line, relative to the project root. A line starting with
# '#' is a comment (inline '#' is not); blank lines are ignored. Nested paths
# are allowed (e.g. frontend/node_modules). Edits apply on the next 'agentbox run'.

`

func DetectMaskDirs(projectDir string) []string {
	noDescend := map[string]bool{".agentbox": true, ".git": true}
	for _, name := range candidateNames {
		noDescend[name] = true
	}

	var found []string
	for _, name := range candidateNames {
		if dirExists(filepath.Join(projectDir, name)) {
			found = append(found, name)
		}
	}

	entries, err := os.ReadDir(projectDir)
	if err != nil {
		sort.Strings(found)
		return found
	}
	for _, e := range entries {
		if !e.IsDir() || noDescend[e.Name()] {
			continue
		}
		for _, name := range candidateNames {
			if dirExists(filepath.Join(projectDir, e.Name(), name)) {
				found = append(found, filepath.ToSlash(filepath.Join(e.Name(), name)))
			}
		}
	}

	sort.Strings(found)
	return found
}

func DefaultFileContent(detected []string) []byte {
	var b strings.Builder
	b.WriteString(fileHeader)

	active := make(map[string]bool, len(detected))
	for _, d := range detected {
		active[d] = true
		fmt.Fprintf(&b, "%s\n", d)
	}

	for _, name := range candidateNames {
		if !active[name] {
			fmt.Fprintf(&b, "# %s\n", name)
		}
	}

	return []byte(b.String())
}

func EnsureFile(path string, detected []string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat masked-dirs file: %w", err)
	}

	if err := os.WriteFile(path, DefaultFileContent(detected), 0o644); err != nil {
		return fmt.Errorf("write masked-dirs file: %w", err)
	}

	return nil
}

func ParseFile(path string) ([]string, error) {
	f, err := os.Open(path) // #nosec G304 -- path is a fixed name under the project's .agentbox
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("open masked-dirs file: %w", err)
	}
	defer f.Close()

	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read masked-dirs file: %w", err)
	}
	return lines, nil
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}
