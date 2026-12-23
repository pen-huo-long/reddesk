// Package linkrouter handles single-instance IPC, Redmine URL matching,
// and opt-in Linux default-browser routing back to a fallback browser.
package linkrouter

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"reddesk/internal/datadir"
)

const configFileName = "link-router.json"

// Config stores non-secret external-link routing preferences.
type Config struct {
	Enabled         bool   `json:"enabled"`
	BaseURL         string `json:"base_url,omitempty"`
	FallbackDesktop string `json:"fallback_desktop,omitempty"`
	FallbackName    string `json:"fallback_name,omitempty"`
	FallbackExec    string `json:"fallback_exec,omitempty"`
}

// BrowserOption describes a real desktop web browser discovered from XDG entries.
type BrowserOption struct {
	DesktopID string
	Name      string
	Exec      string
}

func configPath() (string, error) {
	root, err := datadir.Config()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, configFileName), nil
}

// NormalizeBaseURL validates and canonicalizes an HTTPS Redmine instance base URL.
func NormalizeBaseURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" || u.User != nil {
		return ""
	}
	u.Scheme = "https"
	u.RawQuery = ""
	u.Fragment = ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u.String()
}

// Load reads link-router.json, returning a zero Config when missing or invalid.
func Load() Config {
	p, err := configPath()
	if err != nil {
		return Config{}
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return Config{}
	}
	var cfg Config
	if json.Unmarshal(data, &cfg) != nil {
		return Config{}
	}
	cfg.BaseURL = NormalizeBaseURL(cfg.BaseURL)
	return cfg
}

// Save atomically persists cfg into the profile config directory.
func Save(cfg Config) error {
	cfg.BaseURL = NormalizeBaseURL(cfg.BaseURL)
	p, err := configPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".link-router-*")
	if err != nil {
		return err
	}
	tmpName := f.Name()
	defer os.Remove(tmpName)
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(cfg)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Chmod(tmpName, 0600); err != nil {
		return err
	}
	return os.Rename(tmpName, p)
}

// SyncBaseURL updates the stored Redmine base URL only when it actually changes.
func SyncBaseURL(base string) error {
	norm := NormalizeBaseURL(base)
	if norm == "" {
		return nil
	}
	cfg := Load()
	if cfg.BaseURL == norm {
		return nil
	}
	cfg.BaseURL = norm
	return Save(cfg)
}
