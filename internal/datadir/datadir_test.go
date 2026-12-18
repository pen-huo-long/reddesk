//go:build linux

package datadir

import (
	"path/filepath"
	"testing"

	"reddesk/internal/buildinfo"
)

func TestConfig(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	name := map[string]string{"RedDesk": "reddesk", "RedDesk Dev": "reddesk-dev", "RedDesk Mock": "reddesk-mock"}[buildinfo.Title]
	got, err := Config()
	if err != nil || name == "" || got != filepath.Join(root, name) {
		t.Fatalf("unexpected %q settings path %q: %v", buildinfo.Title, got, err)
	}
}
