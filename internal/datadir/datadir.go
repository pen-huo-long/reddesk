// Package datadir separates local settings for each build profile.
package datadir

import (
	"os"
	"path/filepath"

	"reddesk/internal/buildinfo"
)

func Config() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, buildinfo.Profile), nil
}
