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

	t1 := m.OpenRow(r.Row{ID: 101, Title: "父任务"}, false)
	take()()
	if m.ActiveKey != t1.Key || t1.Title != "#101 工单 101" {
		t.Fatalf("unexpected active tab: %s %+v", m.ActiveKey, t1)
	}

	// 从 #101 打开关联 #202，插入在其右侧；关闭 #202 应通过 MRU 回到 #101
	t2 := m.OpenRow(r.Row{ID: 202, Title: "子任务"}, true)
	take()()
	if m.ActiveKey != t2.Key || len(m.Tabs) != 4 || m.Tabs[3].Key != t2.Key {
		t.Fatalf("unexpected tab insertion: active=%s tabs=%v", m.ActiveKey, len(m.Tabs))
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
	if closed := m.CloseAllUnpinned(); closed != 1 {
		t.Fatalf("expected 1 unpinned tab (search) closed, got %d", closed)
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
	if !m.MoveWidget("builtin:authored", -1) || m.Widgets[1].ID != "builtin:authored" {
		t.Fatalf("move widget failed: %+v", m.Widgets)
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
