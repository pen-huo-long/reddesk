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

const (
	GridCols      = 12
	MinWidgetCols = 3
	MinWidgetRows = 2
)

type Widget struct {
	ID      string     `json:"id"`
	Kind    WidgetKind `json:"kind"`
	Title   string     `json:"title"`
	Preset  string     `json:"preset,omitempty"`
	Limit   int        `json:"limit,omitempty"`
	Col     int        `json:"col"`
	Row     int        `json:"row"`
	ColSpan int        `json:"col_span,omitempty"`
	RowSpan int        `json:"row_span,omitempty"`
}

func DefaultSpan(kind WidgetKind) (colSpan, rowSpan int) {
	if kind == WidgetWeekTime {
		return 6, 2
	}
	return 6, 4
}

func WidgetsOverlap(a, b Widget) bool {
	return a.Col < b.Col+b.ColSpan &&
		b.Col < a.Col+a.ColSpan &&
		a.Row < b.Row+b.RowSpan &&
		b.Row < a.Row+a.RowSpan
}

func CanPlaceWidget(items []Widget, candidate Widget, ignoreID string) bool {
	if candidate.Col < 0 || candidate.Row < 0 ||
		candidate.ColSpan < MinWidgetCols || candidate.RowSpan < MinWidgetRows ||
		candidate.Col+candidate.ColSpan > GridCols {
		return false
	}
	for _, item := range items {
		if item.ID == ignoreID {
			continue
		}
		if WidgetsOverlap(item, candidate) {
			return false
		}
	}
	return true
}

func FindFreeSlot(items []Widget, colSpan, rowSpan int) (col, row int) {
	colSpan = min(max(colSpan, MinWidgetCols), GridCols)
	rowSpan = max(rowSpan, MinWidgetRows)
	for r := 0; ; r++ {
		for c := 0; c <= GridCols-colSpan; c++ {
			cand := Widget{Col: c, Row: r, ColSpan: colSpan, RowSpan: rowSpan}
			if CanPlaceWidget(items, cand, "") {
				return c, r
			}
		}
	}
}

func NormalizeWidgets(items []Widget) []Widget {
	if len(items) == 0 {
		return DefaultWidgets()
	}
	out := make([]Widget, 0, len(items))
	for _, w := range items {
		defColSpan, defRowSpan := DefaultSpan(w.Kind)
		hadSize := w.ColSpan > 0 && w.RowSpan > 0
		if w.ColSpan <= 0 {
			w.ColSpan = defColSpan
		}
		if w.RowSpan <= 0 {
			w.RowSpan = defRowSpan
		}
		w.ColSpan = min(max(w.ColSpan, MinWidgetCols), GridCols)
		w.RowSpan = max(w.RowSpan, MinWidgetRows)
		if !hadSize || !CanPlaceWidget(out, w, "") {
			w.Col, w.Row = FindFreeSlot(out, w.ColSpan, w.RowSpan)
		}
		out = append(out, w)
	}
	return out
}

func DefaultWidgets() []Widget {
	return []Widget{
		{ID: "builtin:assigned", Kind: WidgetAssigned, Title: "指派给我的问题", Limit: 10, Col: 0, Row: 0, ColSpan: 6, RowSpan: 4},
		{ID: "builtin:week_time", Kind: WidgetWeekTime, Title: "本周工时", Col: 6, Row: 0, ColSpan: 6, RowSpan: 2},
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
	return NormalizeWidgets(items), nil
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
