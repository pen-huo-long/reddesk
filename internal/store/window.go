package store

import (
	"encoding/json"
	"os"
	"path/filepath"

	"reddesk/internal/datadir"
)

const (
	DefaultWindowWidth  = 1280
	DefaultWindowHeight = 850
	MinWindowWidth      = 960
	MinWindowHeight     = 640
)

// WindowState 记录主窗口上次关闭时的尺寸、屏幕位置与最大化状态。
type WindowState struct {
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	HasOrigin bool    `json:"has_origin,omitempty"`
	X         float32 `json:"x,omitempty"`
	Y         float32 `json:"y,omitempty"`
	Maximized bool    `json:"maximized,omitempty"`
}

func DefaultWindowState() WindowState {
	return WindowState{
		Width:  DefaultWindowWidth,
		Height: DefaultWindowHeight,
	}
}

func NormalizeWindowState(st WindowState) WindowState {
	if st.Width < MinWindowWidth || st.Width > 7680 {
		st.Width = DefaultWindowWidth
	}
	if st.Height < MinWindowHeight || st.Height > 4320 {
		st.Height = DefaultWindowHeight
	}
	if st.HasOrigin {
		if st.X < -16000 || st.X > 16000 || st.Y < -16000 || st.Y > 16000 {
			st.HasOrigin = false
			st.X, st.Y = 0, 0
		}
	} else {
		st.X, st.Y = 0, 0
	}
	return st
}

func windowStateFile() (string, error) {
	root, err := datadir.Config()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "window.json"), nil
}

func LoadWindowState() WindowState {
	path, err := windowStateFile()
	if err != nil {
		return DefaultWindowState()
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return DefaultWindowState()
	}
	var st WindowState
	if err := json.Unmarshal(b, &st); err != nil {
		return DefaultWindowState()
	}
	return NormalizeWindowState(st)
}

func SaveWindowState(st WindowState) error {
	path, err := windowStateFile()
	if err != nil {
		return err
	}
	st = NormalizeWindowState(st)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".window-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if err := json.NewEncoder(tmp).Encode(st); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
