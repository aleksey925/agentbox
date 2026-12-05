package agentflags

import (
	"fmt"
	"os"
	"strings"

	"github.com/aleksey925/agentbox/internal/agents"
)

const fileHeader = `# Flags each agent is launched with inside the sandbox.
#
# Format: <agent> <flags...>      (one agent per line)
#   *      <flags...>             applies to any agent without its own line
#
# By default no flags are imposed — every agent below is commented out.
# Uncomment a line and add flags (or add your own line) to opt in. Edits apply
# to the next agent launch — even inside a running sandbox — with no rebuild.
# A specific agent line takes precedence over the "*" line.
#
# Available agents:

`

func DefaultFileContent() []byte {
	var b strings.Builder
	b.WriteString(fileHeader)

	suggested := agents.SuggestedFlags()
	for _, name := range agents.AllAgentNames() {
		if flags := suggested[name]; flags != "" {
			fmt.Fprintf(&b, "# %s %s\n", name, flags)
		} else {
			fmt.Fprintf(&b, "# %s\n", name)
		}
	}

	return []byte(b.String())
}

func EnsureFile(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat flags file: %w", err)
	}

	if err := os.WriteFile(path, DefaultFileContent(), 0o644); err != nil {
		return fmt.Errorf("write flags file: %w", err)
	}

	return nil
}
