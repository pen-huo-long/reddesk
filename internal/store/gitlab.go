package store

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"reddesk/internal/datadir"
	"reddesk/internal/gitlab"
)

// GitLabFile holds the per-account JSON path storing non-secret GitLab config.
type GitLabFile string

// GitLabAccountKey returns a stable hash identifying the Redmine account in the keyring.
func GitLabAccountKey(base string, user int) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%d", base, user))))
}

// GitLabAccount returns the local config file path for the given Redmine account.
func GitLabAccount(base string, user int) (GitLabFile, error) {
	root, err := datadir.Config()
	if err != nil {
		return "", err
	}
	return GitLabFile(filepath.Join(root, GitLabAccountKey(base, user)+"-gitlab.json")), nil
}

// Load reads non-secret GitLab config, returning defaults when no file exists yet.
func (f GitLabFile) Load() (gitlab.Config, error) {
	if f == "" {
		return gitlab.DefaultConfig(), nil
	}
	b, err := os.ReadFile(string(f))
	if os.IsNotExist(err) {
		return gitlab.DefaultConfig(), nil
	}
	if err != nil {
		return gitlab.DefaultConfig(), err
	}
	cfg := gitlab.DefaultConfig()
	if err := json.Unmarshal(b, &cfg); err != nil {
		return gitlab.DefaultConfig(), err
	}
	if len(cfg.BranchPrefixes) == 0 {
		cfg.BranchPrefixes = []string{"hotfix", "feature"}
	}
	if cfg.CustomTestBranchVar == "" {
		cfg.CustomTestBranchVar = "BRANCH"
	}
	return cfg, nil
}

// Save atomically persists non-secret GitLab config with 0600 permissions.
func (f GitLabFile) Save(cfg gitlab.Config) error {
	if f == "" {
		return nil
	}
	dir := filepath.Dir(string(f))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".gitlab-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cfg); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), string(f))
}
