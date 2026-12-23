package updater

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"reddesk/internal/datadir"
)

type Settings struct {
	Manual             bool
	AutoDownload       bool
	Skip               string
	DarkMode           bool `json:"dark_mode,omitempty"`
	AutoRefreshMinutes int  `json:"auto_refresh_minutes,omitempty"` // 0=默认5分钟, <0=关闭, >0=指定分钟数
}

func (s Settings) AutoRefreshInterval() time.Duration {
	if s.AutoRefreshMinutes < 0 {
		return 0
	}
	if s.AutoRefreshMinutes == 0 {
		return 5 * time.Minute
	}
	return time.Duration(s.AutoRefreshMinutes) * time.Minute
}

func Load() Settings {
	root, err := datadir.Config()
	if err != nil {
		return Settings{Manual: true}
	}
	data, err := os.ReadFile(filepath.Join(root, "updates.json"))
	if os.IsNotExist(err) {
		return Settings{}
	}
	var s Settings
	if err != nil || json.Unmarshal(data, &s) != nil {
		return Settings{Manual: true}
	}
	return s
}

func (s Settings) Save() error {
	root, err := datadir.Config()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(root, ".updates-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(root, "updates.json"))
}
