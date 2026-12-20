package workbench

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	r "reddesk/internal/redmine"
	"reddesk/internal/store"
)

type stub struct{}

func (stub) Issue(_ context.Context, id int) (r.Issue, error) {
	return r.Issue{ID: id, Subject: "工单 " + strconv.Itoa(id)}, nil
}

func (stub) Wiki(context.Context, r.Row) (r.Wiki, error) { return r.Wiki{}, r.Status(403) }

func (stub) ProjectOptions(context.Context, int) r.ProjectCatalog { return r.ProjectCatalog{} }

func (stub) TimeEntries(context.Context, string, string) ([]r.TimeEntry, error) {
	return []r.TimeEntry{
		{ID: 1, IssueID: 8042, Subject: "重连", Hours: 3.5, SpentOn: "2026-12-18"},
		{ID: 2, Hours: 1.5, Comments: "评审", SpentOn: "2026-12-18"},
	}, nil
}

func (stub) ParseLink(raw string) (r.Row, bool) {
	if strings.HasSuffix(raw, "/issues/8042") {
		return r.Row{ID: 8042}, true
	}
	return r.Row{}, false
}

func (stub) Search(_ context.Context, q r.Query, offset int) (r.Page, error) {
	if q.Text == "expired" {
		return r.Page{}, r.Status(401)
	}
	if q.Wiki {
		return r.Page{Rows: []r.Row{{Title: "手册", Kind: "Wiki", Wiki: "手册", Project: "1"}}, Next: 1, Total: 1}, nil
	}
	if offset == 0 {
		return r.Page{Rows: []r.Row{{ID: 1, Title: q.Text}}, Next: 1, Total: 3, More: true}, nil
	}
	return r.Page{Rows: []r.Row{{ID: 1}, {ID: 2}}, Next: 3, Total: 3}, nil
}

func setup(t *testing.T) (*Model, func() func()) {
	posts := make(chan func(), 16)
	m := New(t.Context(), func(f func()) bool { posts <- f; return true }, "", "", nil)
	m.client = stub{}
	return m, func() func() {
		select {
		case f := <-posts:
			return f
		case <-time.After(2 * time.Second):
			t.Fatal("no update")
			return nil
		}
	}
}

func TestLateResultsAndDualBuckets(t *testing.T) {
	m, take := setup(t)
	m.Query.Text = "first"
	m.RunSearch("all", false)
	oldIssue := take()
	oldWiki := take()

	m.Query.Text = "next"
	m.RunSearch("all", false)
	take()()
	take()()
	oldIssue()
	oldWiki()

	if len(m.IssueResults.Rows) != 1 || m.IssueResults.Rows[0].Title != "next" {
		t.Fatalf("stale issue search: %+v", m.IssueResults.Rows)
	}
	if len(m.WikiResults.Rows) != 1 || m.WikiResults.Rows[0].Wiki != "手册" {
		t.Fatalf("missing wiki results: %+v", m.WikiResults.Rows)
	}

	m.RunSearch("issues", true)
	take()()
	if len(m.IssueResults.Rows) != 2 || m.IssueResults.More || m.IssueResults.Offset != 3 {
		t.Fatalf("pagination failed: %+v", m.IssueResults)
	}
}

func TestTabsMRUPinAndReopen(t *testing.T) {
	m, take := setup(t)
	m.OpenDashboard()
	m.OpenSearch()
	if !m.IsSearchActive() || len(m.Tabs) != 1 || m.Tabs[0].Key != DashboardKey {
		t.Fatalf("search should be a fixed view without adding a tab: active=%s tabs=%+v", m.ActiveKey, m.Tabs)
	}

	// 从搜索打开 #101，关闭后应按 MRU 回到固定搜索界面
	t1 := m.OpenRow(r.Row{ID: 101, Title: "父任务"}, false)
	take()()
	if m.ActiveKey != t1.Key || t1.Title != "#101 工单 101" {
		t.Fatalf("unexpected active tab: %s %+v", m.ActiveKey, t1)
	}
	if !m.CloseTab(t1.Key, false) || !m.IsSearchActive() {
		t.Fatalf("closing tab opened from search should return to search, active=%s", m.ActiveKey)
	}

	// 重新打开 #101 和 #202（插入在右侧），验证关闭回退与左右拖拽排序
	t1 = m.OpenRow(r.Row{ID: 101, Title: "父任务"}, false)
	take()()
	t2 := m.OpenRow(r.Row{ID: 202, Title: "子任务"}, true)
	take()()
	if m.ActiveKey != t2.Key || len(m.Tabs) != 3 || m.Tabs[2].Key != t2.Key {
		t.Fatalf("unexpected tab insertion: active=%s tabs=%v", m.ActiveKey, len(m.Tabs))
	}
	if !m.MoveTab(t2.Key, 1) || m.Tabs[1].Key != t2.Key || m.Tabs[2].Key != t1.Key {
		t.Fatalf("expected #202 moved before #101, tabs=%+v", m.Tabs)
	}
	if m.MoveTab(DashboardKey, 2) {
		t.Fatal("permanent dashboard tab must not move")
	}
	if !m.CloseTab(t2.Key, false) || m.ActiveKey != t1.Key {
		t.Fatalf("closing child should return to parent via MRU, active=%s", m.ActiveKey)
	}

	// 我的工作台常驻首位，不可取消固定或关闭；固定其他标签后仍排在工作台之后
	if !m.Tabs[0].Permanent() || m.CloseTab(DashboardKey, true) {
		t.Fatalf("dashboard tab must be permanent and unclosable: %+v", m.Tabs[0])
	}
	m.TogglePin(DashboardKey)
	if !m.Tabs[0].Pinned || !m.Tabs[0].Permanent() {
		t.Fatalf("dashboard tab must remain pinned: %+v", m.Tabs[0])
	}
	m.TogglePin(t1.Key)
	if !t1.Pinned || m.Tabs[0].Key != DashboardKey || m.Tabs[1].Key != t1.Key {
		t.Fatalf("pinned tab should move after permanent dashboard: tabs[0]=%+v tabs[1]=%+v", m.Tabs[0], m.Tabs[1])
	}
	if m.CloseTab(t1.Key, false) {
		t.Fatal("pinned tab closed without force")
	}
	t3 := m.OpenRow(r.Row{ID: 303, Title: "临时任务"}, false)
	take()()
	if m.MoveTab(t3.Key, 0) || m.Tabs[0].Key != DashboardKey || m.Tabs[1].Key != t1.Key {
		t.Fatalf("unpinned tab must not cross into permanent/pinned zone: %+v", m.Tabs)
	}
	if closed := m.CloseAllUnpinned(); closed != 1 {
		t.Fatalf("expected 1 unpinned tab closed, got %d", closed)
	}
	if len(m.Tabs) != 2 || m.Tabs[0].Key != DashboardKey || m.Tabs[1].Key != t1.Key {
		t.Fatalf("unexpected remaining tabs: %+v", m.Tabs)
	}
	if len(m.ClosedTabs) == 0 {
		t.Fatal("expected closed history")
	}
	reopened := m.ReopenClosed(0)
	if reopened == nil || m.ActiveKey != reopened.Key {
		t.Fatalf("reopen failed: %+v", reopened)
	}

	m.Query.Text = "abc"
	m.SearchRan = true
	m.IssueResults.Rows = []r.Row{{ID: 1, Title: "abc"}}
	m.ClearSearch()
	if m.SearchRan || m.Query.Text != "" || len(m.IssueResults.Rows) != 0 {
		t.Fatalf("ClearSearch should reset search state: ran=%v q=%+v rows=%d", m.SearchRan, m.Query, len(m.IssueResults.Rows))
	}
}

func TestDashboardWidgetsAndSessionExpiry(t *testing.T) {
	m, take := setup(t)
	m.Widgets = store.DefaultWidgets()
	m.RefreshAllWidgets()
	take()()
	take()()
	if ws := m.WidgetState("builtin:week_time"); len(ws.Entries) != 2 {
		t.Fatalf("expected 2 week time entries, got %+v", ws.Entries)
	}
	if !m.AddWidget(store.Widget{ID: "builtin:authored", Kind: store.WidgetAuthored, Title: "我创建的问题"}) {
		t.Fatal("failed to add widget")
	}
	take()()
	// 与默认 assigned (0,0,6,4) 重叠的布局必须被拒绝
	if m.UpdateWidgetLayout("builtin:authored", 0, 0, 6, 4) {
		t.Fatal("overlapping widget layout should be rejected")
	}
	// 无重叠的位置与尺寸必须允许保存
	if !m.UpdateWidgetLayout("builtin:authored", 6, 2, 6, 3) {
		t.Fatal("valid non-overlapping widget layout should succeed")
	}
	// ApplyWidgetsLayout 拒绝重叠，允许合法组合
	badLayout := []store.Widget{
		{ID: "builtin:assigned", Kind: store.WidgetAssigned, Title: "指派给我的问题", Col: 0, Row: 0, ColSpan: 8, RowSpan: 4},
		{ID: "builtin:week_time", Kind: store.WidgetWeekTime, Title: "本周工时", Col: 6, Row: 0, ColSpan: 6, RowSpan: 2},
		{ID: "builtin:authored", Kind: store.WidgetAuthored, Title: "我创建的问题", Col: 6, Row: 2, ColSpan: 6, RowSpan: 3},
	}
	if m.ApplyWidgetsLayout(badLayout) {
		t.Fatal("ApplyWidgetsLayout must reject overlapping widgets")
	}
	goodLayout := []store.Widget{
		{ID: "builtin:assigned", Kind: store.WidgetAssigned, Title: "指派给我的问题", Col: 0, Row: 0, ColSpan: 8, RowSpan: 4},
		{ID: "builtin:week_time", Kind: store.WidgetWeekTime, Title: "本周工时", Col: 8, Row: 0, ColSpan: 4, RowSpan: 2},
		{ID: "builtin:authored", Kind: store.WidgetAuthored, Title: "我创建的问题", Col: 8, Row: 2, ColSpan: 4, RowSpan: 3},
	}
	if !m.ApplyWidgetsLayout(goodLayout) {
		t.Fatal("ApplyWidgetsLayout should save valid non-overlapping layout")
	}
	if !m.RemoveWidget("builtin:authored") || len(m.Widgets) != 2 {
		t.Fatalf("remove widget failed: %+v", m.Widgets)
	}

	m.Query.Text = "expired"
	m.RunSearch("all", false)
	take()()
	take()()
	if m.client != nil || m.Err == "" {
		t.Fatal("expired session retained")
	}
}

func TestLocalFilter(t *testing.T) {
	m, _ := setup(t)
	m.IssueResults.Rows = []r.Row{{ID: 8042, Title: "重连后恢复任务", Project: "Core"}, {ID: 21, Title: "other"}}
	for _, term := range []string{"#8042", "恢复", "core"} {
		if got := m.IssueResults.FilteredRows(term); len(got) != 1 || got[0].ID != 8042 {
			t.Fatal(term, got)
		}
	}
	m.IssueResults.Rows = append(m.IssueResults.Rows, r.Row{ID: 10, Project: "Core"})
	if len(m.IssueResults.FilteredRows("core")) != 2 {
		t.Fatal("forgot next page")
	}
}
