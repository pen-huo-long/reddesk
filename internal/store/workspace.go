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
	WidgetMyMRs    WidgetKind = "my_mrs"
)

const (
	GridCols      = 12
	MinWidgetCols = 3
	MinWidgetRows = 2
)

type Widget struct {
	ID       string     `json:"id"`
	Kind     WidgetKind `json:"kind"`
	Title    string     `json:"title"`
	Preset   string     `json:"preset,omitempty"`
	Limit    int        `json:"limit,omitempty"`
	Sort     string     `json:"sort,omitempty"`     // "", "status", "created_desc", "done_asc"
	Statuses []int      `json:"statuses,omitempty"` // 空表示全部未关闭状态；非空为复选的状态 ID 列表
	MRScope  string     `json:"mr_scope,omitempty"` // "", "assigned", "reviewer", "authored"
	Col      int        `json:"col"`
	Row      int        `json:"row"`
	ColSpan  int        `json:"col_span,omitempty"`
	RowSpan  int        `json:"row_span,omitempty"`
}

func DefaultSpan(kind WidgetKind) (colSpan, rowSpan int) {
	if kind == WidgetWeekTime {
		return 6, 2
	}
	return 6, 4
}

func rowOverlap(a, b Widget) bool {
	return a.Row < b.Row+b.RowSpan && b.Row < a.Row+a.RowSpan
}

func colOverlap(a, b Widget) bool {
	return a.Col < b.Col+b.ColSpan && b.Col < a.Col+a.ColSpan
}

func WidgetsOverlap(a, b Widget) bool {
	return colOverlap(a, b) && rowOverlap(a, b)
}

func ResolveWidgetResize(orig []Widget, id string, targetColSpan, targetRowSpan int) ([]Widget, bool) {
	idx := slices.IndexFunc(orig, func(w Widget) bool { return w.ID == id })
	if idx < 0 {
		return nil, false
	}
	w0 := orig[idx]
	targetColSpan = min(max(targetColSpan, MinWidgetCols), GridCols-w0.Col)
	targetRowSpan = max(targetRowSpan, MinWidgetRows)

	next := slices.Clone(orig)
	wNew := w0
	wNew.ColSpan = targetColSpan
	wNew.RowSpan = targetRowSpan
	next[idx] = wNew

	// 水平方向处理
	if targetColSpan > w0.ColSpan {
		var pushRight func(items []Widget, j, needLeft int) ([]Widget, bool)
		pushRight = func(items []Widget, j, needLeft int) ([]Widget, bool) {
			if needLeft+MinWidgetCols > GridCols {
				return nil, false
			}
			cur := items[j]
			maxSpan := min(cur.ColSpan, GridCols-needLeft)
			for span := maxSpan; span >= MinWidgetCols; span-- {
				trial := slices.Clone(items)
				trial[j].Col = needLeft
				trial[j].ColSpan = span
				var rightConflicts []int
				for k := range trial {
					if k == j || k == idx {
						continue
					}
					if trial[k].Col >= cur.Col && WidgetsOverlap(trial[j], trial[k]) {
						rightConflicts = append(rightConflicts, k)
					}
				}
				slices.SortFunc(rightConflicts, func(a, b int) int {
					if trial[a].Col != trial[b].Col {
						return trial[a].Col - trial[b].Col
					}
					return a - b
				})
				ok := true
				for _, k := range rightConflicts {
					if !WidgetsOverlap(trial[j], trial[k]) {
						continue
					}
					trial, ok = pushRight(trial, k, needLeft+span)
					if !ok {
						break
					}
				}
				if ok && CanPlaceWidget(trial, trial[j], trial[j].ID) {
					return trial, true
				}
			}
			return nil, false
		}

		var conflicts []int
		for j := range next {
			if j == idx {
				continue
			}
			if next[j].Col >= w0.Col && WidgetsOverlap(wNew, next[j]) {
				conflicts = append(conflicts, j)
			}
		}
		slices.SortFunc(conflicts, func(a, b int) int {
			if next[a].Col != next[b].Col {
				return next[a].Col - next[b].Col
			}
			return a - b
		})
		for _, j := range conflicts {
			if !WidgetsOverlap(next[idx], next[j]) {
				continue
			}
			var ok bool
			next, ok = pushRight(next, j, next[idx].Col+next[idx].ColSpan)
			if !ok {
				return nil, false
			}
		}
	} else if targetColSpan < w0.ColSpan {
		oldRight := w0.Col + w0.ColSpan
		newRight := wNew.Col + wNew.ColSpan
		for j := range next {
			if j == idx {
				continue
			}
			if orig[j].Col == oldRight && rowOverlap(w0, orig[j]) {
				candJ := next[j]
				candJ.Col = newRight
				candJ.ColSpan = (orig[j].Col + orig[j].ColSpan) - newRight
				if CanPlaceWidget(next, candJ, candJ.ID) {
					next[j] = candJ
				}
			}
		}
	}

	// 垂直方向处理：向下扩大时级联推挤下方重叠模块
	if targetRowSpan > w0.RowSpan {
		changed := true
		for changed {
			changed = false
			for i := range next {
				for k := range next {
					if k == i || k == idx {
						continue
					}
					if next[k].Row >= next[i].Row && WidgetsOverlap(next[i], next[k]) {
						target := next[i].Row + next[i].RowSpan
						if next[k].Row < target {
							next[k].Row = target
							changed = true
						}
					}
				}
			}
		}
	}

	for _, w := range next {
		if !CanPlaceWidget(next, w, w.ID) {
			return nil, false
		}
	}
	return next, true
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
