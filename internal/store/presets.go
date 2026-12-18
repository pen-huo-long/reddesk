// Package store keeps only user-defined queries, never credentials or responses.
package store

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"reddesk/internal/datadir"
	"reddesk/internal/redmine"
)

type Preset struct {
	Name  string
	Query redmine.Query
}

type File string

func Account(base string, user int) (File, error) {
	root, e := datadir.Config()
	if e != nil {
		return "", e
	}
	return File(filepath.Join(root, fmt.Sprintf("%x.json", sha256.Sum256([]byte(fmt.Sprintf("%s/%d", base, user)))))), nil
}

func (f File) Load() ([]Preset, error) {
	b, e := os.ReadFile(string(f))
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var items []Preset
	e = json.Unmarshal(b, &items)
	return items, e
}

func (f File) Save(items []Preset) error {
	dir := filepath.Dir(string(f))
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	tmp, e := os.CreateTemp(dir, ".presets-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	if e = json.NewEncoder(tmp).Encode(items); e != nil {
		tmp.Close()
		return e
	}
	if e = tmp.Close(); e != nil {
		return e
	}
	return os.Rename(tmp.Name(), string(f))
}
