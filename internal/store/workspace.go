package store

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"reddesk/internal/datadir"
)

type WidgetKind string

const (
	WidgetAssigned WidgetKind = "assigned"
	WidgetWeekTime WidgetKind = "week_time"
	WidgetAuthored WidgetKind = "authored"
	WidgetWatched  WidgetKind = "watched"
	WidgetPreset   WidgetKind = "preset"
)

type Widget struct {
	ID     string     `json:"id"`
	Kind   WidgetKind `json:"kind"`
	Title  string     `json:"title"`
	Preset string     `json:"preset,omitempty"`
	Limit  int        `json:"limit,omitempty"`
}

func DefaultWidgets() []Widget {
	return []Widget{
		{ID: "builtin:assigned", Kind: WidgetAssigned, Title: "指派给我的问题", Limit: 10},
		{ID: "builtin:week_time", Kind: WidgetWeekTime, Title: "本周工时"},
	}
}

type WorkspaceStore string

func WorkspaceFile(base string, user int) (WorkspaceStore, error) {
	root, err := datadir.Config()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%d", base, user)))
	return WorkspaceStore(filepath.Join(root, fmt.Sprintf("%x-workspace.json", sum))), nil
}

func (f WorkspaceStore) Load() ([]Widget, error) {
	if f == "" {
		return DefaultWidgets(), nil
	}
	b, err := os.ReadFile(string(f))
	if os.IsNotExist(err) {
		return DefaultWidgets(), nil
	}
	if err != nil {
		return nil, err
	}
	var items []Widget
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return DefaultWidgets(), nil
	}
	return items, nil
}

func (f WorkspaceStore) Save(items []Widget) error {
	if f == "" {
		return os.ErrInvalid
	}
	dir := filepath.Dir(string(f))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".workspace-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := json.NewEncoder(tmp).Encode(slices.Clone(items)); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), string(f))
}
