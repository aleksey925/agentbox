package cli

import (
	"fmt"
	"runtime/debug"
)

const shortHashLen = 7

type BuildInfo struct {
	Version string
	Commit  string
}

func NewBuildInfo(version string) BuildInfo {
	return BuildInfo{Version: version, Commit: vcsRevision()}
}

func (b BuildInfo) Display() string {
	if b.Commit == "" {
		return b.Version
	}
	return fmt.Sprintf("%s (%s)", b.Version, b.Commit)
}

func vcsRevision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return extractRevision(info.Settings)
}

func extractRevision(settings []debug.BuildSetting) string {
	for _, s := range settings {
		if s.Key == "vcs.revision" && len(s.Value) >= shortHashLen {
			return s.Value[:shortHashLen]
		}
	}
	return ""
}
