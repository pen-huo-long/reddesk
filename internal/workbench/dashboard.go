package workbench

import (
	"context"
	"errors"
	"slices"
	"time"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
	"reddesk/internal/store"
)

type WidgetData struct {
	task
	Busy             bool
	LoadingMore      bool
	refreshing       bool
	Err              string
	Rows             []r.Row
	MRs              []gitlab.MergeRequest
	Total            int
	Offset           int
	More             bool
	Entries          []r.TimeEntry
	WeekFrom, WeekTo string
	ListVersion      uint64
	LastSyncedAt     time.Time
	LastCheckedAt    time.Time
	query            r.Query
}

// MRCounts returns total and per-role counts across all cached MRs.
func (ws *WidgetData) MRCounts() (all, authored, assigned, reviewer int) {
	if ws == nil {
		return 0, 0, 0, 0
	}
	all = len(ws.MRs)
	for _, mr := range ws.MRs {
		if mr.MyAuthored {
			authored++
		}
		if mr.MyAssigned {
			assigned++
		}
		if mr.MyReviewer {
			reviewer++
		}
	}
	return all, authored, assigned, reviewer
}

// FilteredMRs returns the cached MR subset matching scope ("", "authored", "assigned", "reviewer").
func (ws *WidgetData) FilteredMRs(scope string) []gitlab.MergeRequest {
	if ws == nil {
		return nil
	}
	switch normalizeWidgetMRScope(scope) {
	case "authored":
		var out []gitlab.MergeRequest
		for _, mr := range ws.MRs {
			if mr.MyAuthored {
				out = append(out, mr)
			}
		}
		return out
	case "assigned":
		var out []gitlab.MergeRequest
		for _, mr := range ws.MRs {
			if mr.MyAssigned {
				out = append(out, mr)
			}
		}
		return out
	case "reviewer":
		var out []gitlab.MergeRequest
		for _, mr := range ws.MRs {
			if mr.MyReviewer {
				out = append(out, mr)
			}
		}
		return out
	default:
		return ws.MRs
	}
}

func widgetPageSize(w store.Widget) int {
	rowSpan := w.RowSpan
	if rowSpan <= 0 {
		rowSpan = 5
	}
	estHeight := float32(rowSpan)*84 - 44
	n := int(estHeight/58) + 4
	return min(max(n, 10), 25)
}

func widgetSortParam(sort string) string {
	switch sort {
	case "status":
		return "status:asc,updated_on:desc,id:desc"
	case "created_desc":
		return "created_on:desc,id:desc"
	case "done_asc":
		return "done_ratio:asc,updated_on:desc,id:desc"
	default:
		return ""
	}
}

func normalizeWidgetSort(sort string) string {
	switch sort {
	case "status", "created_desc", "done_asc":
		return sort
	default:
		return ""
	}
}

func normalizeWidgetStatuses(ids []int) []int {
	if len(ids) == 0 {
		return nil
	}
	var out []int
	for _, id := range ids {
		if id > 0 && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

func (m *Model) widgetQuery(w store.Widget) (r.Query, string) {
	var q r.Query
	switch w.Kind {
	case store.WidgetAssigned:
		q = r.TodoQuery()
		if statuses := normalizeWidgetStatuses(w.Statuses); len(statuses) > 0 {
			q.Statuses = statuses
		}
		if s := widgetSortParam(w.Sort); s != "" {
			q.Sort = s
		}
	case store.WidgetAuthored:
		q = r.Query{Authored: true, Statuses: []int{-1}}
	case store.WidgetWatched:
		q = r.Query{Watched: true, Statuses: []int{-1}}
	case store.WidgetPreset:
		found := false
		for _, p := range m.Presets {
			if p.Name == w.Preset {
				q = p.Query.Clone()
				found = true
				break
			}
		}
		if !found {
			return r.Query{}, "关联的预设已不存在"
		}
	default:
		q = r.TodoQuery()
	}
	q.Limit = widgetPageSize(w)
	return q, ""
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
		if w.Kind != store.WidgetWeekTime && w.Kind != store.WidgetMyMRs {
			m.RefreshWidget(w.ID)
		}
	}
}

func (m *Model) RefreshGitLabWidgets() {
	for _, w := range m.Widgets {
		if w.Kind == store.WidgetMyMRs {
			m.RefreshWidget(w.ID)
		}
	}
}

func (m *Model) RefreshWidget(id string) {
	m.refreshWidgetMode(id, false)
}

func (m *Model) refreshWidgetMode(id string, silent bool) {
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
	if silent && (ws.Busy || ws.LoadingMore || ws.refreshing) {
		return
	}
	ws.refreshing = false
	ctx, seq := ws.task.begin(m.ctx)
	post := m.post
	if !silent {
		ws.Busy = true
		ws.Err = ""
	}
	ws.LastCheckedAt = time.Now()

	if widget.Kind == store.WidgetMyMRs {
		gl := m.gitlabClient
		if gl == nil {
			ws.Busy = false
			ws.LoadingMore = false
			ws.MRs = nil
			ws.Total = 0
			ws.Err = "尚未配置 GitLab，请在「设置 → GitLab 集成」中完成配置"
			return
		}
		if !silent {
			ws.LoadingMore = false
			ws.Offset = 0
			ws.More = false
		}
		go func() {
			var mrs []gitlab.MergeRequest
			var changed bool
			var err error
			if silent {
				mrs, changed, err = gl.MyMergeRequestsIfModified(ctx, "")
				if err == nil && !changed {
					post(func() {
						if seq == ws.task.seq && m.gitlabClient == gl {
							ws.LastCheckedAt = time.Now()
							m.autoRefreshFailures = 0
						}
					})
					return
				}
			} else {
				mrs, err = gl.MyMergeRequests(ctx, "")
			}
			if err == nil && ctx.Err() == nil && len(mrs) > 0 {
				enrichMRPipelines(ctx, gl, mrs, 20)
			}
			post(func() {
				if seq != ws.task.seq || m.gitlabClient != gl || m.client != c {
					return
				}
				if !silent {
					ws.Busy = false
				}
				if err != nil {
					if silent {
						m.noteAutoRefreshFailure()
						return
					}
					ws.Err = err.Error()
					return
				}
				now := time.Now()
				ws.LastSyncedAt = now
				ws.LastCheckedAt = now
				m.autoRefreshFailures = 0
				ws.MRs = mrs
				ws.Total = len(mrs)
				ws.ListVersion++
				if ids := gitlab.ExtractTitleIssueIDs(mrs); len(ids) > 0 {
					m.EnsureIssueRefs(ids, 0)
				}
			})
		}()
		return
	}

	if widget.Kind == store.WidgetWeekTime {
		from, to := CurrentWeekRange(time.Now())
		ws.WeekFrom, ws.WeekTo = from, to
		go func() {
			entries, err := c.TimeEntries(ctx, from, to)
			post(func() {
				if seq != ws.task.seq || m.client != c {
					return
				}
				if !silent {
					ws.Busy = false
				}
				if err != nil {
					if silent {
						m.noteAutoRefreshFailure()
						return
					}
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
				now := time.Now()
				ws.LastSyncedAt = now
				ws.LastCheckedAt = now
				m.autoRefreshFailures = 0
				ws.Entries = entries
			})
		}()
		return
	}

	q, errMsg := m.widgetQuery(*widget)
	if errMsg != "" {
		ws.Busy = false
		ws.LoadingMore = false
		ws.Err = errMsg
		return
	}
	if !silent {
		ws.LoadingMore = false
		ws.Offset = 0
		ws.More = false
	}
	ws.query = q
	ws.refreshing = silent
	target := 0
	if silent {
		target = ws.Offset
	}
	go func() {
		p, err := searchWidgetPages(ctx, c, q, target)
		post(func() {
			if seq != ws.task.seq || m.client != c {
				return
			}
			ws.refreshing = false
			if !silent {
				ws.Busy = false
			}
			if err != nil {
				if silent {
					m.noteAutoRefreshFailure()
					return
				}
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				ws.Err = err.Error()
				return
			}
			now := time.Now()
			ws.LastSyncedAt = now
			ws.LastCheckedAt = now
			m.autoRefreshFailures = 0
			total := max(p.Total, len(p.Rows))
			ws.Rows = p.Rows
			ws.Total = total
			ws.Offset = p.Next
			ws.More = p.More && p.Next > 0 && len(p.Rows) > 0
			if !silent {
				ws.ListVersion++
			}
			m.CacheRows(p.Rows)
		})
	}()
}

// Refresh the loaded range atomically, retaining the old rows on failure.
func searchWidgetPages(ctx context.Context, c reader, q r.Query, target int) (r.Page, error) {
	p, err := c.Search(ctx, q, 0)
	if err != nil || !p.More || p.Next <= 0 || p.Next >= target {
		return p, err
	}
	seen := make(map[string]bool, len(p.Rows))
	for _, row := range p.Rows {
		seen[row.Key()] = true
	}
	for p.More && p.Next < target {
		next, err := c.Search(ctx, q, p.Next)
		if err != nil {
			return r.Page{}, err
		}
		if next.Next <= p.Next {
			p.More = false
			break
		}
		for _, row := range next.Rows {
			if k := row.Key(); !seen[k] {
				p.Rows = append(p.Rows, row)
				seen[k] = true
			}
		}
		p.Next, p.More, p.Total = next.Next, next.More, next.Total
	}
	return p, nil
}

// LoadMoreWidget 按当前查询游标拉取下一页工作台任务，去重后追加到已有列表。
func (m *Model) LoadMoreWidget(id string) {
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
	if widget == nil || widget.Kind == store.WidgetWeekTime || widget.Kind == store.WidgetMyMRs {
		return
	}
	ws := m.WidgetState(id)
	if ws.Busy || ws.LoadingMore || ws.refreshing || !ws.More {
		return
	}
	seq := ws.task.seq
	offset := ws.Offset
	q := ws.query.Clone()
	ctx := m.ctx
	post := m.post
	ws.LoadingMore = true
	ws.Err = ""
	go func() {
		p, err := c.Search(ctx, q, offset)
		post(func() {
			if seq != ws.task.seq || m.client != c {
				return
			}
			ws.LoadingMore = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				ws.Err = err.Error()
				return
			}
			seen := make(map[string]bool, len(ws.Rows))
			for _, row := range ws.Rows {
				seen[row.Key()] = true
			}
			var added []r.Row
			for _, row := range p.Rows {
				k := row.Key()
				if seen[k] {
					continue
				}
				seen[k] = true
				ws.Rows = append(ws.Rows, row)
				added = append(added, row)
			}
			ws.Offset = p.Next
			ws.More = p.More && p.Next > offset && len(p.Rows) > 0
			ws.Total = max(max(ws.Total, p.Total), len(ws.Rows))
			if len(added) > 0 {
				ws.ListVersion++
				m.CacheRows(added)
			}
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

func normalizeWidgetMRScope(scope string) string {
	switch scope {
	case "assigned", "reviewer", "authored":
		return scope
	default:
		return ""
	}
}

func (m *Model) UpdateWidgetMRScope(id, scope string) bool {
	idx := slices.IndexFunc(m.Widgets, func(item store.Widget) bool { return item.ID == id })
	if idx < 0 {
		return false
	}
	next := slices.Clone(m.Widgets)
	next[idx].MRScope = normalizeWidgetMRScope(scope)
	if !m.SaveWidgets(next) {
		return false
	}
	if ws := m.WidgetStates[id]; ws != nil && !ws.LastSyncedAt.IsZero() && ws.Err == "" {
		ws.ListVersion++
		return true
	}
	m.RefreshWidget(id)
	return true
}

func (m *Model) UpdateWidgetFilter(id, sort string, statuses []int) bool {
	idx := slices.IndexFunc(m.Widgets, func(item store.Widget) bool { return item.ID == id })
	if idx < 0 {
		return false
	}
	next := slices.Clone(m.Widgets)
	next[idx].Sort = normalizeWidgetSort(sort)
	next[idx].Statuses = normalizeWidgetStatuses(statuses)
	if !m.SaveWidgets(next) {
		return false
	}
	m.RefreshWidget(id)
	return true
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
