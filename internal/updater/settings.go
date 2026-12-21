package updater

import (
	"encoding/json"
	"os"
	"path/filepath"

	"reddesk/internal/datadir"
)

type Settings struct {
	Manual       bool
	AutoDownload bool
	Skip         string
	DarkMode     bool `json:"dark_mode,omitempty"`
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
