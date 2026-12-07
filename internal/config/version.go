package config

import (
	"fmt"
	"regexp"
)

var versionPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func ValidateVersion(version string) error {
	if version == "." || version == ".." || !versionPattern.MatchString(version) {
		return fmt.Errorf("invalid version %q", version)
	}
	return nil
}
