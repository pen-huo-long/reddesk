package workbench

import (
	"errors"
	"slices"
	"time"

	r "reddesk/internal/redmine"
	"reddesk/internal/store"
)

type WidgetData struct {
	task
	Busy             bool
	Err              string
	Rows             []r.Row
	Total            int
	Entries          []r.TimeEntry
	WeekFrom, WeekTo string
}

func CurrentWeekRange(now time.Time) (from, to string) {
	weekday := (int(now.Weekday()) + 6) % 7
	monday := now.AddDate(0, 0, -weekday)
	sunday := monday.AddDate(0, 0, 6)
	return monday.Format("2006-01-02"), sunday.Format("2006-01-02")
}

func (m *Model) WidgetState(id string) *WidgetData {
	ws := m.WidgetStates[id]
	if ws == nil {
		ws = &WidgetData{}
		m.WidgetStates[id] = ws
	}
	return ws
}

func (m *Model) RefreshAllWidgets() {
	for _, w := range m.Widgets {
		m.RefreshWidget(w.ID)
	}
}

func (m *Model) RefreshWeekTimeWidgets() {
	for _, w := range m.Widgets {
		if w.Kind == store.WidgetWeekTime {
			m.RefreshWidget(w.ID)
		}
	}
}

func (m *Model) RefreshIssueWidgets() {
	for _, w := range m.Widgets {
		if w.Kind != store.WidgetWeekTime {
			m.RefreshWidget(w.ID)
		}
	}
}

func (m *Model) RefreshWidget(id string) {
	c := m.client
	if c == nil {
		return
	}
	var widget *store.Widget
	for i := range m.Widgets {
		if m.Widgets[i].ID == id {
			widget = &m.Widgets[i]
			break
		}
	}
	if widget == nil {
		return
	}
	ws := m.WidgetState(id)
	ctx, seq := ws.task.begin(m.ctx)
	post := m.post
	ws.Busy = true
	ws.Err = ""

	if widget.Kind == store.WidgetWeekTime {
		from, to := CurrentWeekRange(time.Now())
		ws.WeekFrom, ws.WeekTo = from, to
		go func() {
			entries, err := c.TimeEntries(ctx, from, to)
			post(func() {
				if seq != ws.task.seq || m.client != c {
					return
				}
				ws.Busy = false
				if err != nil {
					if errors.Is(err, r.Status(401)) {
						m.Logout(err.Error())
						return
					}
					if errors.Is(err, r.Status(403)) || errors.Is(err, r.Status(404)) {
						ws.Err = "当前实例未启用工时或无查看权限"
						return
					}
					ws.Err = err.Error()
					return
				}
				ws.Entries = entries
			})
		}()
		return
	}

	var q r.Query
	switch widget.Kind {
	case store.WidgetAssigned:
		q = r.TodoQuery()
	case store.WidgetAuthored:
		q = r.Query{Authored: true, Statuses: []int{-1}}
	case store.WidgetWatched:
		q = r.Query{Watched: true, Statuses: []int{-1}}
	case store.WidgetPreset:
		found := false
		for _, p := range m.Presets {
			if p.Name == widget.Preset {
				q = p.Query.Clone()
				found = true
				break
			}
		}
		if !found {
			ws.Busy = false
			ws.Err = "关联的预设已不存在"
			return
		}
	default:
		q = r.TodoQuery()
	}

	const maxWidgetRows = 200
	go func() {
		var rows []r.Row
		seen := make(map[string]bool)
		total := 0
		offset := 0
		for {
			p, err := c.Search(ctx, q, offset)
			if err != nil {
				post(func() {
					if seq != ws.task.seq || m.client != c {
						return
					}
					ws.Busy = false
					if errors.Is(err, r.Status(401)) {
						m.Logout(err.Error())
						return
					}
					ws.Err = err.Error()
				})
				return
			}
			if p.Total > total {
				total = p.Total
			}
			for _, row := range p.Rows {
				k := row.Key()
				if seen[k] {
					continue
				}
				seen[k] = true
				rows = append(rows, row)
				if len(rows) >= maxWidgetRows {
					break
				}
			}
			if !p.More || p.Next <= offset || len(p.Rows) == 0 || len(rows) >= maxWidgetRows {
				break
			}
			offset = p.Next
		}
		if total < len(rows) {
			total = len(rows)
		}
		post(func() {
			if seq != ws.task.seq || m.client != c {
				return
			}
			ws.Busy = false
			ws.Rows = rows
			ws.Total = total
			m.CacheRows(rows)
		})
	}()
}

func (m *Model) SaveWidgets(items []store.Widget) bool {
	if m.workspaceFile != "" && m.workspaceFile.Save(items) != nil {
		m.Message = "无法保存工作台配置，请检查配置目录"
		return false
	}
	m.Widgets = slices.Clone(items)
	return true
}

func (m *Model) AddWidget(w store.Widget) bool {
	if w.ID == "" {
		return false
	}
	if slices.ContainsFunc(m.Widgets, func(item store.Widget) bool { return item.ID == w.ID }) {
		return false
	}
	defCol, defRow := store.DefaultSpan(w.Kind)
	if w.ColSpan <= 0 {
		w.ColSpan = defCol
	}
	if w.RowSpan <= 0 {
		w.RowSpan = defRow
	}
	if !store.CanPlaceWidget(m.Widgets, w, "") {
		w.Col, w.Row = store.FindFreeSlot(m.Widgets, w.ColSpan, w.RowSpan)
	}
	next := append(slices.Clone(m.Widgets), w)
	if !m.SaveWidgets(next) {
		return false
	}
	m.RefreshWidget(w.ID)
	return true
}

func (m *Model) UpdateWidgetLayout(id string, col, row, colSpan, rowSpan int) bool {
	idx := slices.IndexFunc(m.Widgets, func(item store.Widget) bool { return item.ID == id })
	if idx < 0 {
		return false
	}
	cand := m.Widgets[idx]
	cand.Col = col
	cand.Row = row
	cand.ColSpan = colSpan
	cand.RowSpan = rowSpan
	if !store.CanPlaceWidget(m.Widgets, cand, id) {
		return false
	}
	next := slices.Clone(m.Widgets)
	next[idx] = cand
	return m.SaveWidgets(next)
}

func (m *Model) ApplyWidgetsLayout(items []store.Widget) bool {
	if len(items) != len(m.Widgets) {
		return false
	}
	known := make(map[string]bool, len(m.Widgets))
	for _, w := range m.Widgets {
		known[w.ID] = true
	}
	for _, w := range items {
		if !known[w.ID] || !store.CanPlaceWidget(items, w, w.ID) {
			return false
		}
		delete(known, w.ID)
	}
	return m.SaveWidgets(items)
}

func (m *Model) ResetWidgets() bool {
	defaults := store.DefaultWidgets()
	if !m.SaveWidgets(defaults) {
		return false
	}
	m.RefreshAllWidgets()
	return true
}

func (m *Model) RemoveWidget(id string) bool {
	idx := slices.IndexFunc(m.Widgets, func(item store.Widget) bool { return item.ID == id })
	if idx < 0 {
		return false
	}
	if ws := m.WidgetStates[id]; ws != nil {
		ws.task.stop()
		delete(m.WidgetStates, id)
	}
	next := slices.Delete(slices.Clone(m.Widgets), idx, idx+1)
	return m.SaveWidgets(next)
}

func (m *Model) MoveWidget(id string, delta int) bool {
	idx := slices.IndexFunc(m.Widgets, func(item store.Widget) bool { return item.ID == id })
	if idx < 0 {
		return false
	}
	target := idx + delta
	if target < 0 || target >= len(m.Widgets) {
		return false
	}
	next := slices.Clone(m.Widgets)
	next[idx], next[target] = next[target], next[idx]
	return m.SaveWidgets(next)
}
