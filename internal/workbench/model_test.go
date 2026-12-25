package workbench

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	r "reddesk/internal/redmine"
	"reddesk/internal/store"
)

type stub struct {
	mu             sync.Mutex
	commentErr     error
	commentHit     int
	updateErr      error
	updateHit      int
	createErr      error
	createHit      int
	timeErr        error
	timeHit        int
	timeUpdateErr  error
	timeUpdateHit  int
	lastTimeUpdate r.UpdateTimeEntryRequest
	timeDeleteErr  error
	timeDeleteHit  int
	lastTimeDelete int
}

func (*stub) Issue(_ context.Context, id int) (r.Issue, error) {
	if id == 40404 {
		return r.Issue{}, r.Status(404)
	}
	if id == 8031 {
		return r.Issue{
			ID:      id,
			Tracker: r.Ref{ID: 2, Name: "Task"},
			Project: r.Ref{ID: 2, Name: "平台工程"},
			Subject: "工单 " + strconv.Itoa(id),
		}, nil
	}
	return r.Issue{ID: id, Tracker: r.Ref{ID: 2, Name: "Task"}, Subject: "工单 " + strconv.Itoa(id)}, nil
}

func (*stub) Wiki(context.Context, r.Row) (r.Wiki, error) { return r.Wiki{}, r.Status(403) }

func (*stub) ProjectOptions(context.Context, int) r.ProjectCatalog { return r.ProjectCatalog{} }

func (*stub) TrackerCustomFields(_ context.Context, _ int, trackerID int) []r.Ref {
	if trackerID == 1 {
		return []r.Ref{{ID: 10, Name: "分支名称"}, {ID: 11, Name: "测试任务类型"}}
	}
	return []r.Ref{{ID: 10, Name: "分支名称"}, {ID: 12, Name: "实际完成日期"}}
}

func (*stub) TrackerFormMeta(_ context.Context, _ int, trackerID, _ int) (r.IssuePageMeta, []r.Ref) {
	if trackerID == 1 {
		return r.IssuePageMeta{
			TrackerID:       1,
			StatusID:        1,
			CoreFields:      map[string]bool{"description": true, "fixed_version_id": true},
			RequiredCore:    map[string]bool{"fixed_version_id": true},
			AllowedStatuses: []r.Ref{{ID: 1, Name: "新建"}, {ID: 2, Name: "处理中"}},
			CustomFields: map[int]r.CustomFieldDef{
				10: {ID: 10, Name: "分支名称", Required: true},
				11: {ID: 11, Name: "测试任务类型", Required: true},
			},
		}, []r.Ref{{ID: 10, Name: "分支名称"}, {ID: 11, Name: "测试任务类型"}}
	}
	return r.IssuePageMeta{
		TrackerID:       2,
		StatusID:        1,
		CoreFields:      map[string]bool{"description": true, "fixed_version_id": true},
		AllowedStatuses: []r.Ref{{ID: 2, Name: "处理中"}, {ID: 3, Name: "已解决"}},
		CustomFields: map[int]r.CustomFieldDef{
			10: {ID: 10, Name: "分支名称", Required: false},
			12: {ID: 12, Name: "实际完成日期", Required: false},
		},
	}, []r.Ref{{ID: 10, Name: "分支名称"}, {ID: 12, Name: "实际完成日期"}}
}

func (*stub) UpdateWiki(context.Context, r.UpdateWikiRequest) error {
	return nil
}

func (*stub) IssueBriefs(_ context.Context, ids []int) (map[int]r.IssueBrief, error) {
	out := make(map[int]r.IssueBrief, len(ids))
	for _, id := range ids {
		if id == 99999 {
			continue
		}
		out[id] = r.IssueBrief{
			ID:      id,
			Tracker: "Task",
			Subject: "引用工单 " + strconv.Itoa(id),
			Status:  "Open",
		}
	}
	return out, nil
}

func (*stub) UserAvatar(context.Context, int, string) ([]byte, error) { return nil, nil }

func (*stub) UsersByIDs(_ context.Context, ids []int) map[int]r.User {
	out := make(map[int]r.User, len(ids))
	for _, id := range ids {
		out[id] = r.User{ID: id, Login: "user" + strconv.Itoa(id), Lastname: "成员", Firstname: strconv.Itoa(id)}
	}
	return out
}

func (*stub) TimeEntries(context.Context, string, string) ([]r.TimeEntry, error) {
	return []r.TimeEntry{
		{ID: 1, IssueID: 8042, Subject: "重连", Hours: 3.5, SpentOn: "2026-12-18"},
		{ID: 2, Hours: 1.5, Comments: "评审", SpentOn: "2026-12-18"},
	}, nil
}

func (*stub) ParseLink(raw string) (r.Row, bool) {
	if strings.HasSuffix(raw, "/issues/8042") {
		return r.Row{ID: 8042}, true
	}
	return r.Row{}, false
}

func (*stub) ParseIssueListLink(raw string) (r.IssueListSpec, bool) {
	if strings.Contains(raw, "/issues?") || strings.HasSuffix(raw, "/issues") {
		return r.DefaultIssueListSpec(""), true
	}
	return r.IssueListSpec{}, false
}

func (*stub) IssueList(_ context.Context, _ r.IssueListSpec, off, _ int) (r.Page, error) {
	return r.Page{
		Rows:  []r.Row{{ID: 8042, Title: "工单 8042", State: "处理中", Kind: "Task"}},
		Total: 1,
		Next:  off + 1,
	}, nil
}

func (*stub) FetchIssueListMeta(_ context.Context, slug string) (r.IssueListMeta, error) {
	return r.IssueListMeta{
		ProjectSlug: slug,
		Filters:     map[string]r.FilterDef{},
	}, nil
}

func (*stub) FetchFilterValues(_ context.Context, _, _ string) ([]r.FilterOption, error) {
	return nil, nil
}

func (*stub) UploadAttachment(_ context.Context, filename string, _ []byte) (r.UploadToken, error) {
	return r.UploadToken{Token: "tok-" + filename, Filename: filename, ContentType: "text/plain"}, nil
}

func (s *stub) AddComment(_ context.Context, _ int, _ string, _ bool, _ []r.UploadToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commentHit++
	return s.commentErr
}

func (s *stub) UpdateIssue(context.Context, int, string, r.IssuePatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updateHit++
	return s.updateErr
}

func (s *stub) CreateIssue(_ context.Context, req r.CreateIssueRequest) (r.Issue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.createHit++
	if s.createErr != nil {
		return r.Issue{}, s.createErr
	}
	return r.Issue{ID: 9001, Subject: req.Subject}, nil
}

func (s *stub) CreateTimeEntry(_ context.Context, req r.CreateTimeEntryRequest) (r.TimeEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timeHit++
	if s.timeErr != nil {
		return r.TimeEntry{}, s.timeErr
	}
	return r.TimeEntry{ID: 501, IssueID: req.IssueID, Hours: req.Hours}, nil
}

func (s *stub) UpdateTimeEntry(_ context.Context, req r.UpdateTimeEntryRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timeUpdateHit++
	s.lastTimeUpdate = req
	return s.timeUpdateErr
}

func (s *stub) DeleteTimeEntry(_ context.Context, id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timeDeleteHit++
	s.lastTimeDelete = id
	return s.timeDeleteErr
}

func (*stub) FetchIssuePageMeta(context.Context, int) (r.IssuePageMeta, error) {
	return r.IssuePageMeta{}, nil
}

func (*stub) ToggleChecklistItem(context.Context, int, int, string, bool) error {
	return nil
}

func (*stub) CreateRelation(_ context.Context, issueID, targetID int, relationType string) (r.Relation, error) {
	return r.Relation{From: issueID, To: targetID, Kind: relationType}, nil
}

func (*stub) Search(_ context.Context, q r.Query, offset int) (r.Page, error) {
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
	m.client = &stub{}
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

func TestNavigationHistoryStack(t *testing.T) {
	m, take := setup(t)
	m.OpenDashboard()
	t1 := m.OpenRow(r.Row{ID: 101, Title: "父任务"}, false)
	take()()

	m.RecordNav(NavEntry{Key: t1.Key, Kind: TabIssue, Row: t1.Row, SubTab: "详情", ScrollY: 120})
	// 相近位置（<2px）重复记录合并；不同位置（如页内跳 #note-N）保留两条以便后退回原处
	m.RecordNav(NavEntry{Key: t1.Key, Kind: TabIssue, Row: t1.Row, SubTab: "详情", ScrollY: 121})
	if len(m.NavBack) != 1 || m.NavBack[0].ScrollY != 121 {
		t.Fatalf("expected deduplicated nav entry with updated ScrollY=121, got %+v", m.NavBack)
	}
	m.RecordNav(NavEntry{Key: t1.Key, Kind: TabIssue, Row: t1.Row, SubTab: "详情", ScrollY: 240})
	if len(m.NavBack) != 2 || m.NavBack[1].ScrollY != 240 {
		t.Fatalf("expected distinct scroll position pushed for in-tab jump, got %+v", m.NavBack)
	}

	t2 := m.OpenRow(r.Row{ID: 202, Title: "子任务"}, true)
	take()()
	// 关闭 t1 后测试后退会自动重新打开
	if !m.CloseTab(t1.Key, false) {
		t.Fatal("failed to close t1")
	}

	back, ok := m.GoBack(NavEntry{Key: t2.Key, Kind: TabIssue, Row: t2.Row, SubTab: "评论", ScrollY: 50})
	if !ok || back.Key != t1.Key || back.ScrollY != 240 || back.SubTab != "详情" {
		t.Fatalf("unexpected GoBack target: ok=%v entry=%+v", ok, back)
	}
	if m.ActiveKey != t1.Key || !m.CanGoForward() {
		t.Fatalf("expected t1 reopened and forward available: active=%s fwd=%d", m.ActiveKey, len(m.NavForward))
	}
	take()() // t1 reload

	fwd, ok := m.GoForward(NavEntry{Key: t1.Key, Kind: TabIssue, Row: t1.Row, SubTab: "详情", ScrollY: 240})
	if !ok || fwd.Key != t2.Key || fwd.SubTab != "评论" || fwd.ScrollY != 50 {
		t.Fatalf("unexpected GoForward target: ok=%v entry=%+v", ok, fwd)
	}
	if m.ActiveKey != t2.Key {
		t.Fatalf("expected active=%s, got %s", t2.Key, m.ActiveKey)
	}
}

func TestPresetOrderDuplicateRenameDeleteAndSnapshot(t *testing.T) {
	m, take := setup(t)
	tmp := t.TempDir()
	m.file = store.File(filepath.Join(tmp, "presets.json"))
	m.workspaceFile = store.WorkspaceStore(filepath.Join(tmp, "workspace.json"))

	pA := store.Preset{Name: "Alpha", Query: r.Query{Text: "alpha"}}
	pB := store.Preset{Name: "Beta", Query: r.Query{Text: "beta"}}
	if !m.Save([]store.Preset{pA, pB}) {
		t.Fatal("failed to save presets")
	}
	m.Widgets = []store.Widget{
		{ID: "preset:Alpha", Kind: store.WidgetPreset, Title: "预设：Alpha", Preset: "Alpha", Col: 0, Row: 0, ColSpan: 6, RowSpan: 4},
	}

	// 复制与防重名
	dup, ok := m.DuplicatePreset(0)
	if !ok || dup.Name != "Alpha 副本" || len(m.Presets) != 3 {
		t.Fatalf("duplicate failed: ok=%v dup=%+v len=%d", ok, dup, len(m.Presets))
	}
	dup2, ok := m.DuplicatePreset(0)
	if !ok || dup2.Name != "Alpha 副本 2" {
		t.Fatalf("second duplicate naming failed: ok=%v dup=%+v", ok, dup2)
	}

	// 排序
	if !m.MovePreset(0, 1) || m.Presets[1].Name != "Alpha" {
		t.Fatalf("move down failed: %+v", m.Presets)
	}
	if m.MovePreset(0, -1) {
		t.Fatal("move up at index 0 should fail")
	}
	if !m.MovePreset(1, -1) || m.Presets[0].Name != "Alpha" {
		t.Fatalf("move up failed: %+v", m.Presets)
	}

	// 首次切换到 Alpha 发起查询，然后切到 Beta，再切回 Alpha 命中快照并保留滚动偏移与分类
	if _, hit := m.SwitchPreset("Alpha", "issues", 0, 0); hit {
		t.Fatal("first switch to Alpha should miss snapshot")
	}
	take()()
	take()()
	m.Local = "local-a"
	if _, hit := m.SwitchPreset("Beta", "wiki", 180, 90); hit {
		t.Fatal("first switch to Beta should miss snapshot")
	}
	take()()
	take()()

	snap, hit := m.SwitchPreset("Alpha", "issues", 40, 0)
	if !hit || snap.Category != "wiki" || snap.IssueScrollY != 180 || snap.WikiScrollY != 90 || m.Local != "local-a" {
		t.Fatalf("expected snapshot hit for Alpha: hit=%v snap=%+v local=%q", hit, snap, m.Local)
	}

	// 改名联动快照、ActivePreset 与工作台模块
	if !m.RenamePreset(0, "AlphaNew") {
		t.Fatal("rename failed")
	}
	if m.ActivePreset != "AlphaNew" {
		t.Fatalf("active preset not updated: %q", m.ActivePreset)
	}
	if _, ok := m.SearchSnapshots["AlphaNew"]; !ok {
		t.Fatal("snapshot key not renamed")
	}
	if m.Widgets[0].Preset != "AlphaNew" || m.Widgets[0].Title != "预设：AlphaNew" {
		t.Fatalf("widget not synced on rename: %+v", m.Widgets[0])
	}

	// 删除清理
	if !m.DeletePreset(0) || m.ActivePreset != "" {
		t.Fatalf("delete failed: active=%q", m.ActivePreset)
	}
	if _, ok := m.SearchSnapshots["AlphaNew"]; ok {
		t.Fatal("deleted preset snapshot should be cleaned")
	}
}

func TestCommentDraftUploadQuoteAndSubmit(t *testing.T) {
	m, take := setup(t)
	s := m.client.(*stub)
	m.OpenRow(r.Row{ID: 8042, Title: "重连"}, false)
	take()()

	m.QuoteJournal(8042, "周宁", "第一行\n第二行")
	d := m.CommentDraft(8042)
	if !strings.Contains(d.Notes, "> 周宁 写道：") || !strings.Contains(d.Notes, "> 第二行") {
		t.Fatalf("unexpected quote: %q", d.Notes)
	}

	tmp := filepath.Join(t.TempDir(), "log.txt")
	if err := os.WriteFile(tmp, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.AddCommentFiles(8042, []string{tmp})
	// 上传中禁止发送
	m.SubmitComment(8042)
	if d.Submitting {
		t.Fatal("should not submit while attachment uploading")
	}
	take()()
	if len(d.Attachments) != 1 || d.Attachments[0].Token == "" || d.Attachments[0].Uploading {
		t.Fatalf("upload failed: %+v", d.Attachments)
	}

	// 失败时保留草稿与附件 token
	s.commentErr = errors.New("网络错误")
	d.Private = true
	m.SubmitComment(8042)
	// 防重复提交
	m.SubmitComment(8042)
	take()()
	if d.Submitting || d.Err == "" || !d.Private || d.Attachments[0].Token == "" || s.commentHit != 1 {
		t.Fatalf("expected failed submit to retain draft and block duplicate: draft=%+v hits=%d", d, s.commentHit)
	}

	// 成功时清空草稿并刷新工单
	s.commentErr = nil
	m.SubmitComment(8042)
	take()()
	take()() // ReloadTab
	if d.Notes != "" || d.Private || len(d.Attachments) != 0 || m.Message != "评论已发送" {
		t.Fatalf("expected draft cleared after success: draft=%+v msg=%q", d, m.Message)
	}
}

func TestParseHoursAndIssueEditConflictAndTimeEntry(t *testing.T) {
	for raw, want := range map[string]float64{
		"1:30":  1.5,
		"0:45":  0.75,
		"2.25":  2.25,
		"2 h":   2,
		"1.5小时": 1.5,
	} {
		got, err := ParseHours(raw)
		if err != nil || got != want {
			t.Fatalf("ParseHours(%q) = %v, %v (want %v)", raw, got, err, want)
		}
	}
	for _, bad := range []string{"", "0", "-1", "1:60", "abc"} {
		if _, err := ParseHours(bad); err == nil {
			t.Fatalf("ParseHours(%q) expected error", bad)
		}
	}

	m, take := setup(t)
	s := m.client.(*stub)
	m.Catalog.Activities = []r.Ref{{ID: 1, Name: "开发"}}
	m.Widgets = store.DefaultWidgets()
	est := 5.0
	base := r.Issue{
		ID: 8042, Subject: "原标题", Description: "原描述",
		Project:  r.Ref{ID: 1, Name: "示例项目"},
		Status:   r.Ref{ID: 1, Name: "处理中"},
		Assignee: r.Ref{ID: 1, Name: "林舟"},
		Allowed:  []r.Ref{{ID: 1, Name: "处理中"}, {ID: 2, Name: "新建"}},
		Estimate: &est,
		Updated:  "2026-12-18T02:20:00Z",
	}
	m.OpenRow(r.Row{ID: 8042, Title: "原标题"}, false)
	take()()

	m.OpenIssueEdit(base)
	take()() // LoadProjectOptions
	take()() // EnsureIssuePageMeta
	d := m.EditDraft(8042)
	if _, changed, err := BuildIssuePatch(d); err != nil || changed {
		t.Fatalf("expected no diff initially: changed=%v err=%v", changed, err)
	}
	d.Subject = "新标题"
	d.AssignedToID = 0
	d.Estimate = ""
	patch, changed, err := BuildIssuePatch(d)
	if err != nil || !changed || patch.Subject == nil || *patch.Subject != "新标题" || patch.AssignedToID == nil || *patch.AssignedToID != 0 || !patch.ClearEstimate {
		t.Fatalf("unexpected patch: %+v changed=%v err=%v", patch, changed, err)
	}

	// 并发冲突保留本地输入
	s.mu.Lock()
	s.updateErr = &r.ConflictError{
		Issue:           r.Issue{ID: 8042, Subject: "远端标题", Updated: "2026-12-18T03:00:00Z"},
		ExpectedUpdated: base.Updated,
		ActualUpdated:   "2026-12-18T03:00:00Z",
	}
	s.mu.Unlock()
	m.SubmitIssueEdit(8042, false)
	m.SubmitIssueEdit(8042, false) // 防重复
	take()()
	s.mu.Lock()
	uh := s.updateHit
	s.mu.Unlock()
	if d.Conflict == nil || d.Subject != "新标题" || uh != 1 {
		t.Fatalf("expected conflict to retain input and block duplicate: draft=%+v hits=%d", d, uh)
	}

	// 强制覆盖成功
	s.mu.Lock()
	s.updateErr = nil
	s.mu.Unlock()
	m.SubmitIssueEdit(8042, true)
	take()()
	take()() // ReloadTab
	take()() // RefreshIssueWidgets (assigned)
	if d.Open || m.Message != "工单已更新" {
		t.Fatalf("expected edit closed after overwrite: open=%v msg=%q", d.Open, m.Message)
	}

	// 登记工时独立提交并刷新本周工时模块
	m.OpenTimeEntry(base)
	td := m.TimeDraft(8042)
	td.Hours = "1:30"
	td.Comments = "测试排查"
	m.SubmitTimeEntry(8042)
	m.SubmitTimeEntry(8042) // 防重复
	take()()
	take()() // ReloadTab
	take()() // RefreshWeekTimeWidgets
	s.mu.Lock()
	th := s.timeHit
	s.mu.Unlock()
	if td.Open || th != 1 || m.Message != "已登记工时 1.5 h" {
		t.Fatalf("unexpected time entry result: open=%v hits=%d msg=%q", td.Open, th, m.Message)
	}
}

func TestNewIssueAndSubtaskFlow(t *testing.T) {
	m, take := setup(t)
	s := m.client.(*stub)
	m.Catalog.Projects = []r.Ref{{ID: 1, Name: "示例项目"}, {ID: 2, Name: "基础设施"}}
	m.Catalog.Trackers = []r.Ref{{ID: 1, Name: "Bug"}, {ID: 2, Name: "Task"}}
	m.Catalog.Statuses = []r.Ref{{ID: 1, Name: "新建"}}
	m.Catalog.Priorities = []r.Ref{{ID: 1, Name: "普通"}, {ID: 2, Name: "高"}}

	parent := r.Issue{
		ID: 8042, Subject: "父工单",
		Project:  r.Ref{ID: 1, Name: "示例项目"},
		Version:  r.Ref{ID: 1, Name: "v2.1"},
		Category: r.Ref{ID: 1, Name: "网络"},
		Priority: r.Ref{ID: 2, Name: "高"},
	}
	m.OpenRow(r.Row{ID: 8042, Title: "父工单"}, false)
	take()()

	m.OpenNewIssue(&parent)
	take()() // LoadProjectOptions(1)
	take()() // LoadTrackerFields(1, 1)
	d := m.NewIssue
	if d == nil || d.ParentID != 8042 || d.ProjectID != 1 || d.VersionID != 1 || d.PriorityID != 1 || d.StatusID != 1 {
		t.Fatalf("subtask should prefill parent project/version while defaulting priority=Normal(1) status=New(1): %+v", d)
	}
	d.AssignedToID = 1
	m.SetNewIssueProject(2)
	take()() // LoadProjectOptions(2)
	take()() // LoadTrackerFields(2, 1)
	if d.AssignedToID != 0 || d.VersionID != 0 || d.CategoryID != 0 || d.ProjectID != 2 {
		t.Fatalf("project switch should clear project-scoped fields: %+v", d)
	}
	// CloseSearch 返回上一个打开的标签页
	m.OpenSearch()
	if !m.IsSearchActive() {
		t.Fatal("expected search active")
	}
	if !m.CloseSearch() || m.IsSearchActive() || m.ActiveKey != "issue:8042" {
		t.Fatalf("CloseSearch should return to issue:8042, got active=%q", m.ActiveKey)
	}

	// 提交失败保留草稿且防重发
	d.Subject = "新子任务"
	s.mu.Lock()
	s.createErr = errors.New("创建失败")
	s.mu.Unlock()
	m.SubmitNewIssue()
	m.SubmitNewIssue()
	take()()
	if m.NewIssue == nil || m.NewIssue.Err == "" || m.NewIssue.Subject != "新子任务" || s.createHit != 1 {
		t.Fatalf("expected failure to keep draft and block duplicate: draft=%+v hits=%d", m.NewIssue, s.createHit)
	}

	// 提交成功关闭表单、打开新标签并刷新父单
	s.mu.Lock()
	s.createErr = nil
	s.mu.Unlock()
	m.SubmitNewIssue()
	take()()
	take()() // OpenRow(9001)
	take()() // ReloadTab(8042)
	if m.NewIssue != nil || m.ActiveKey != "issue:9001" || m.Message != "已创建工单 #9001" {
		t.Fatalf("unexpected create success state: draft=%+v active=%q msg=%q", m.NewIssue, m.ActiveKey, m.Message)
	}
}

func TestCustomFieldsParentEstimateAndPasteBytes(t *testing.T) {
	m, take := setup(t)
	m.Catalog.Projects = []r.Ref{{ID: 1, Name: "示例项目"}}
	m.Catalog.Trackers = []r.Ref{{ID: 1, Name: "Bug"}, {ID: 2, Name: "Task"}}

	// 剪贴板图片内存字节上传并保留即时预览数据
	m.AddCommentBytes(8042, "clipboard-1.png", []byte("png-bytes"))
	cd := m.CommentDraft(8042)
	if len(cd.Attachments) != 1 || len(cd.Attachments[0].PreviewData) == 0 {
		t.Fatalf("expected local preview bytes immediately: %+v", cd.Attachments)
	}
	imgs, sig1 := LocalImages(cd.Attachments)
	if sig1 == 0 || len(imgs["clipboard-1.png"]) == 0 {
		t.Fatalf("LocalImages failed: sig=%d", sig1)
	}
	take()()

	// 本地图片文件在上传完成前即回填 PreviewData，且签名随内容变化
	tmpImg := filepath.Join(t.TempDir(), "local.png")
	if err := os.WriteFile(tmpImg, []byte("png-local-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.AddCommentFiles(8042, []string{tmpImg})
	take()() // 先回填本地预览字节
	take()() // 上传完成回调
	imgs2, sig2 := LocalImages(m.CommentDraft(8042).Attachments)
	if sig2 == sig1 || len(imgs2["local.png"]) == 0 {
		t.Fatalf("expected updated LocalImages signature and local.png bytes, sig1=%d sig2=%d", sig1, sig2)
	}

	// 编辑草稿 Diff 支持 ParentID、Estimate(h:mm) 与自定义字段
	ed := &IssueEditDraft{
		Base: r.Issue{
			ID: 8042, Subject: "原标题",
			Parent: r.Ref{ID: 100},
			Fields: []r.Ref{{ID: 10, Name: "分支名称", Value: "old"}},
		},
		Subject:      "原标题",
		ParentID:     "167209",
		Estimate:     "1:30",
		CustomFields: []CustomFieldInput{{ID: 10, Name: "分支名称", Value: "new", OrigValue: "old"}},
	}
	patch, changed, err := BuildIssuePatch(ed)
	if err != nil || !changed || patch.ParentID == nil || *patch.ParentID != 167209 || patch.Estimate == nil || *patch.Estimate != 1.5 || patch.CustomFields[10] != "new" {
		t.Fatalf("unexpected patch: %+v changed=%v err=%v", patch, changed, err)
	}

	// 新建草稿切换跟踪动态切换精确自定义字段，并保留同名 ID 已填值
	m.OpenNewIssue(nil)
	take()()
	take()()
	m.SyncNewIssueCustomFields()
	if len(m.NewIssue.CustomFields) != 2 || m.NewIssue.CustomFields[1].Name != "测试任务类型" {
		t.Fatalf("expected tracker 1 fields, got %+v (trackerFields=%+v projID=%d trackerID=%d)", m.NewIssue.CustomFields, m.TrackerFields, m.NewIssue.ProjectID, m.NewIssue.TrackerID)
	}
	m.NewIssue.CustomFields[0].Value = "feature/keep"
	m.SetNewIssueTracker(2)
	take()()
	m.SyncNewIssueCustomFields()
	if len(m.NewIssue.CustomFields) != 2 || m.NewIssue.CustomFields[1].Name != "实际完成日期" || m.NewIssue.CustomFields[0].Value != "feature/keep" {
		t.Fatalf("expected tracker 2 fields keeping branch value, got %+v", m.NewIssue.CustomFields)
	}
	// 全局 Catalog 不应被 tracker 1 的 Required=true 污染
	if m.Catalog.CustomFields[10].Required {
		t.Fatal("global Catalog.CustomFields must not be polluted by per-tracker Required")
	}
	if m.NewIssue.CustomFields[0].Required {
		t.Fatal("tracker 2 分支名称 should not be required")
	}

	// 编辑工单切换跟踪类型联动刷新字段与允许状态
	editIssue := r.Issue{
		ID:      8042,
		Project: r.Ref{ID: 1, Name: "P1"},
		Tracker: r.Ref{ID: 1, Name: "Bug"},
		Status:  r.Ref{ID: 1, Name: "新建"},
		Subject: "编辑联动测试",
		Allowed: []r.Ref{{ID: 1, Name: "新建"}, {ID: 2, Name: "处理中"}},
		Fields:  []r.Ref{{ID: 10, Name: "分支名称", Value: "feature/init"}, {ID: 11, Name: "测试任务类型", Value: "功能测试"}},
	}
	m.OpenIssueEdit(editIssue)
	take()() // EnsureIssuePageMeta（ProjectCatalogID==1 已缓存，不再发 LoadProjectOptions）
	m.SetEditIssueTracker(8042, 2)
	d := m.EditDraft(8042)
	if len(d.CustomFields) != 2 || d.CustomFields[1].Name != "实际完成日期" || d.CustomFields[0].Value != "feature/init" {
		t.Fatalf("expected edit fields switched to tracker 2, got %+v", d.CustomFields)
	}
	if d.StatusID != 2 || len(d.AllowedStatuses) != 2 || d.AllowedStatuses[0].ID != 2 {
		t.Fatalf("expected edit status adjusted to tracker 2 allowed statuses, got status=%d allowed=%+v", d.StatusID, d.AllowedStatuses)
	}
}

func TestDefaultNewProjectIDAndWikiDraft(t *testing.T) {
	m, take := setup(t)
	m.Catalog.Projects = []r.Ref{
		{ID: 1, Name: "Alpha"},
		{ID: 2, Name: "Beta", Parent: &r.Ref{ID: 1, Name: "Alpha"}},
		{ID: 3, Name: "Gamma"},
	}
	m.WidgetStates["builtin:assigned"] = &WidgetData{
		Rows: []r.Row{
			{ID: 1, Project: "Gamma"},
			{ID: 2, Project: "Gamma"},
			{ID: 3, Project: "Alpha"},
		},
	}
	if got := m.DefaultNewProjectID(); got != 3 {
		t.Fatalf("expected most frequent project 3, got %d", got)
	}
	m.LastNewProjectID = 2
	if got := m.DefaultNewProjectID(); got != 2 {
		t.Fatalf("expected remembered project 2, got %d", got)
	}

	tab := &Tab{
		Key:  "wiki:demo/Guide",
		Kind: TabWiki,
		Row:  r.Row{Project: "demo", Wiki: "Guide"},
		Wiki: r.Wiki{Title: "Guide", Text: "旧正文", Version: 3},
	}
	m.Tabs = append(m.Tabs, tab)
	m.OpenWikiEdit(tab)
	wd := m.WikiDraft(tab.Key)
	if !wd.Open || wd.Text != "旧正文" || wd.BaseVersion != 3 {
		t.Fatalf("unexpected wiki draft: %+v", wd)
	}
	wd.Text = "新正文"
	m.SubmitWikiEdit(tab.Key)
	take()() // UpdateWiki
	take()() // ReloadTab -> Wiki
	if wd.Open || m.Message != "Wiki 已更新" {
		t.Fatalf("expected wiki edit submitted and closed, open=%v msg=%q", wd.Open, m.Message)
	}
}

func TestEnsureIssueRefsCacheAndMissing(t *testing.T) {
	m, take := setup(t)
	m.EnsureIssueRefs([]int{8029, 8029, 99999}, 0)
	take()()
	if m.IssueRefs[8029].Subject != "引用工单 8029" || m.IssueRefVer == 0 {
		t.Fatalf("expected cached issue ref 8029, got %+v ver=%d", m.IssueRefs[8029], m.IssueRefVer)
	}
	if !m.issueRefMissing[99999] {
		t.Fatalf("expected missing issue ref 99999 recorded")
	}
	prevVer := m.IssueRefVer
	m.EnsureIssueRefs([]int{8029, 99999}, 0)
	if m.IssueRefVer != prevVer {
		t.Fatalf("cached/missing refs should not trigger version bump")
	}
}

func TestWidgetPaginationAndDedup(t *testing.T) {
	m, take := setup(t)
	m.Widgets = []store.Widget{{ID: "assigned", Kind: store.WidgetAssigned, Title: "指派给我的问题", ColSpan: 6, RowSpan: 5}}
	m.RefreshWidget("assigned")
	take()()

	ws := m.WidgetState("assigned")
	if len(ws.Rows) != 1 || ws.Offset != 1 || !ws.More || ws.Total != 3 {
		t.Fatalf("expected first page only (1 row, offset=1, more=true, total=3), got len=%d offset=%d more=%v total=%d",
			len(ws.Rows), ws.Offset, ws.More, ws.Total)
	}
	if ws.query.Limit < 10 {
		t.Fatalf("expected positive widget page size, got %d", ws.query.Limit)
	}

	m.LoadMoreWidget("assigned")
	if !ws.LoadingMore {
		t.Fatal("expected LoadingMore=true while fetching next page")
	}
	take()()
	if ws.LoadingMore || ws.More || len(ws.Rows) != 2 || ws.Rows[0].ID != 1 || ws.Rows[1].ID != 2 {
		t.Fatalf("expected deduped 2 rows after LoadMoreWidget, got loadingMore=%v more=%v rows=%+v",
			ws.LoadingMore, ws.More, ws.Rows)
	}
}

func TestUpdateWidgetFilterAndRestoreTabs(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m, take := setup(t)
	m.UserID = 1
	m.Base = "https://example.invalid/redmine"
	m.Widgets = []store.Widget{{ID: "assigned", Kind: store.WidgetAssigned, Title: "指派给我的问题", ColSpan: 6, RowSpan: 4}}
	if !m.UpdateWidgetFilter("assigned", "status", []int{2, 1, 2}) {
		t.Fatal("UpdateWidgetFilter failed")
	}
	take()()
	if m.Widgets[0].Sort != "status" || !slices.Equal(m.Widgets[0].Statuses, []int{1, 2}) {
		t.Fatalf("unexpected normalized widget filter: %+v", m.Widgets[0])
	}
	q, errMsg := m.widgetQuery(m.Widgets[0])
	if errMsg != "" || q.Sort != "status:asc,updated_on:desc,id:desc" || !slices.Equal(q.Statuses, []int{1, 2}) {
		t.Fatalf("unexpected widgetQuery: q=%+v err=%q", q, errMsg)
	}
	// 保存并恢复更新重启标签页
	m.OpenDashboard()
	t1 := m.OpenRow(r.Row{ID: 8042, Title: "示例一"}, false)
	t1.Pinned = true
	m.OpenRow(r.Row{ID: 8031, Title: "示例二"}, false)
	m.ActivateTab("issue:8042")
	if err := m.SaveTabsForUpdate(); err != nil {
		t.Fatalf("SaveTabsForUpdate failed: %v", err)
	}
	m2, _ := setup(t)
	m2.UserID = 1
	m2.Base = m.Base
	m2.Tabs = nil
	m2.OpenDashboard()
	m2.restoreUpdateTabs(m.Base, 1)
	if m2.ActiveKey != "issue:8042" || len(m2.Tabs) < 3 {
		t.Fatalf("expected restored tabs active=issue:8042, got active=%q tabs=%d", m2.ActiveKey, len(m2.Tabs))
	}
	if tab := m2.findTab("issue:8042"); tab == nil || !tab.Pinned {
		t.Fatalf("expected issue:8042 pinned after restore: %+v", tab)
	}
	// 旧排序选项 created_asc / done_desc 归一化为空（最近更新）
	if !m.UpdateWidgetFilter("assigned", "created_asc", nil) {
		t.Fatal("UpdateWidgetFilter legacy created_asc failed")
	}
	take()()
	if m.Widgets[0].Sort != "" {
		t.Fatalf("expected legacy sort created_asc normalized to empty, got %q", m.Widgets[0].Sort)
	}
	if !m.UpdateWidgetFilter("assigned", "done_desc", nil) {
		t.Fatal("UpdateWidgetFilter legacy done_desc failed")
	}
	take()()
	if m.Widgets[0].Sort != "" {
		t.Fatalf("expected legacy sort done_desc normalized to empty, got %q", m.Widgets[0].Sort)
	}
}

func TestTimeEntryEditFlow(t *testing.T) {
	m, take := setup(t)
	s := m.client.(*stub)
	m.Catalog.Activities = []r.Ref{{ID: 1, Name: "开发"}, {ID: 2, Name: "测试"}}
	m.Widgets = []store.Widget{{ID: "weektime", Kind: store.WidgetWeekTime, Title: "本周工时", ColSpan: 6, RowSpan: 2}}

	entry := r.TimeEntry{
		ID:       101,
		IssueID:  8042,
		Project:  r.Ref{ID: 1, Name: "示例项目"},
		Activity: r.Ref{ID: 1, Name: "开发"},
		Hours:    3.5,
		Comments: "旧备注",
		SpentOn:  "2026-12-22",
	}
	m.OpenTimeEntryEdit(entry)
	if m.TimeEdit == nil || !m.TimeEdit.Open || m.TimeEdit.EntryID != 101 || m.TimeEdit.Hours != "3.5" || m.TimeEdit.IssueText != "8042" {
		t.Fatalf("unexpected TimeEdit draft: %+v", m.TimeEdit)
	}
	// 自动识别开窗缺失的 tracker
	take()()
	if m.TimeEdit.IssueTracker != "Task" || m.TimeEdit.ProjectID != 1 {
		t.Fatalf("expected tracker/project resolved on open, got %+v", m.TimeEdit)
	}
	// 输入新单号自动识别新项目与标题
	m.LookupTimeEditIssue("8031")
	take()()
	if m.TimeEdit.IssueID != 8031 || m.TimeEdit.ProjectID != 2 || m.TimeEdit.ProjectName != "平台工程" || m.TimeEdit.Subject != "工单 8031" {
		t.Fatalf("expected issue 8031 project resolved, got %+v", m.TimeEdit)
	}
	// 无效单号拦截
	m.LookupTimeEditIssue("40404")
	take()()
	if m.TimeEdit.LookupErr == "" || m.TimeEdit.IssueID != 0 {
		t.Fatalf("expected lookup error for missing issue, got %+v", m.TimeEdit)
	}
	m.LookupTimeEditIssue("8031")
	// 缓存命中不需额外异步 take
	if m.TimeEdit.IssueID != 8031 || m.TimeEdit.ProjectID != 2 || m.TimeEdit.LookupErr != "" {
		t.Fatalf("expected cached lookup for 8031, got %+v", m.TimeEdit)
	}
	// 非法工时拦截
	m.TimeEdit.Hours = "0"
	m.SubmitTimeEntryEdit()
	if m.TimeEdit.Err == "" {
		t.Fatal("expected validation error for 0 hours")
	}
	// 正常提交并刷新本周工时
	m.TimeEdit.Hours = "2:30"
	m.TimeEdit.ActivityID = 2
	m.TimeEdit.Comments = "新备注"
	m.SubmitTimeEntryEdit()
	m.SubmitTimeEntryEdit() // 防重复
	take()()
	take()() // RefreshWeekTimeWidgets
	s.mu.Lock()
	hits := s.timeUpdateHit
	last := s.lastTimeUpdate
	s.mu.Unlock()
	if hits != 1 || m.TimeEdit != nil || m.Message != "已更新工时 2.5 h" {
		t.Fatalf("unexpected edit result: hits=%d draft=%+v msg=%q", hits, m.TimeEdit, m.Message)
	}
	if last.ID != 101 || last.IssueID != 8031 || last.ProjectID != 2 || last.Hours != 2.5 || last.ActivityID != 2 || last.Comments != "新备注" {
		t.Fatalf("unexpected UpdateTimeEntryRequest: %+v", last)
	}

	// 测试删除工时流程（8042 已在上方缓存或直接用原项目）
	m.OpenTimeEntryEdit(entry)
	m.DeleteTimeEntry()
	m.DeleteTimeEntry() // 防重复
	take()()
	take()() // RefreshWeekTimeWidgets
	s.mu.Lock()
	delHits := s.timeDeleteHit
	delID := s.lastTimeDelete
	s.mu.Unlock()
	if delHits != 1 || delID != 101 || m.TimeEdit != nil || m.Message != "已删除工时记录" {
		t.Fatalf("unexpected delete result: hits=%d id=%d draft=%+v msg=%q", delHits, delID, m.TimeEdit, m.Message)
	}
}

func TestIssueRefsBoundedEviction(t *testing.T) {
	m := New(t.Context(), func(fn func()) bool { fn(); return true }, "", "", nil)
	total := maxIssueRefs + 120
	for i := 1; i <= total; i++ {
		m.putIssueBrief(r.IssueBrief{ID: i, Subject: "item"})
	}
	if len(m.IssueRefs) != maxIssueRefs {
		t.Fatalf("expected IssueRefs bounded to %d, got %d", maxIssueRefs, len(m.IssueRefs))
	}
	if _, ok := m.IssueRefs[1]; ok {
		t.Fatal("expected oldest entry #1 to be evicted")
	}
	if _, ok := m.IssueRefs[total]; !ok {
		t.Fatalf("expected newest entry #%d to be retained", total)
	}
}

func TestSearchSnapshotsBounded(t *testing.T) {
	m := New(t.Context(), func(fn func()) bool { fn(); return true }, "", "", nil)
	for i := 1; i <= maxSearchSnapshots+4; i++ {
		m.ActivePreset = fmt.Sprintf("p-%d", i)
		m.SaveSearchSnapshot("issues", 0, 0)
	}
	if len(m.SearchSnapshots) != maxSearchSnapshots {
		t.Fatalf("expected SearchSnapshots bounded to %d, got %d", maxSearchSnapshots, len(m.SearchSnapshots))
	}
	if _, ok := m.SearchSnapshots["p-1"]; ok {
		t.Fatal("expected oldest snapshot p-1 to be evicted")
	}
	lastKey := fmt.Sprintf("p-%d", maxSearchSnapshots+4)
	if _, ok := m.SearchSnapshots[lastKey]; !ok {
		t.Fatalf("expected active snapshot %s to be retained", lastKey)
	}
}

func TestCloseTabPrunesEmptyDraftsAndAllowsSchemaEviction(t *testing.T) {
	m := New(t.Context(), func(fn func()) bool { fn(); return true }, "", "", nil)
	tabEmpty := &Tab{Key: "issue:1", Kind: TabIssue, Row: r.Row{ID: 1}}
	tabDirty := &Tab{Key: "issue:2", Kind: TabIssue, Row: r.Row{ID: 2}}
	m.Tabs = []*Tab{tabEmpty, tabDirty}
	m.ActiveKey = tabEmpty.Key
	_ = m.CommentDraft(1)
	_ = m.EditDraft(1)
	_ = m.TimeDraft(1)
	_ = m.RelationDraft(1)
	m.CommentDraft(2).Notes = "保留未提交内容"
	m.EditDraft(2).Open = true

	if !m.CloseTab(tabEmpty.Key, true) || !m.CloseTab(tabDirty.Key, true) {
		t.Fatal("expected CloseTab success")
	}
	if _, ok := m.CommentDrafts[1]; ok {
		t.Fatal("expected empty CommentDraft pruned")
	}
	if _, ok := m.EditDrafts[1]; ok {
		t.Fatal("expected empty EditDraft pruned")
	}
	if _, ok := m.TimeDrafts[1]; ok {
		t.Fatal("expected empty TimeDraft pruned")
	}
	if _, ok := m.RelationDrafts[1]; ok {
		t.Fatal("expected empty RelationDraft pruned")
	}
	if _, ok := m.CommentDrafts[2]; !ok {
		t.Fatal("expected non-empty CommentDraft retained")
	}
	if _, ok := m.EditDrafts[2]; !ok {
		t.Fatal("expected open EditDraft retained")
	}

	// 验证大量空壳 EditDraft 不会阻断 IssueSchemas 超限淘汰
	for id := 10; id < 10+maxIssueSchemas+20; id++ {
		_ = m.EditDraft(id) // 未打开的空壳草稿
		m.storeIssueSchema(id, 1, 1, r.IssuePageMeta{TrackerID: 1})
	}
	if _, ok := m.IssueSchemas[10]; ok {
		t.Fatal("expected inactive IssueSchema #10 evicted despite empty EditDraft")
	}
	lastID := 10 + maxIssueSchemas + 19
	if _, ok := m.IssueSchemas[lastID]; !ok {
		t.Fatalf("expected newest IssueSchema #%d retained", lastID)
	}
}

func TestEditDraftHasChangesAndCloseDeletes(t *testing.T) {
	m, _ := setup(t)
	issue := r.Issue{
		ID:       901,
		Subject:  "原标题",
		Project:  r.Ref{ID: 1, Name: "示例"},
		Tracker:  r.Ref{ID: 1, Name: "Bug"},
		Status:   r.Ref{ID: 1, Name: "Open"},
		Priority: r.Ref{ID: 1, Name: "Normal"},
	}
	m.OpenIssueEdit(issue)
	ed := m.EditDraft(901)
	if ed.HasChanges() {
		t.Fatal("expected clean issue draft to report no changes")
	}
	ed.Subject = "新标题"
	if !ed.HasChanges() {
		t.Fatal("expected modified issue draft to report changes")
	}
	m.CloseIssueEdit(901)
	if _, ok := m.EditDrafts[901]; ok {
		t.Fatal("expected CloseIssueEdit to delete draft completely")
	}

	tab := &Tab{
		Key:  "wiki:demo:Guide",
		Kind: TabWiki,
		Row:  r.Row{Kind: "Wiki", Project: "demo", Wiki: "Guide"},
		Wiki: r.Wiki{Title: "Guide", Text: "旧正文", Version: 1},
	}
	m.OpenWikiEdit(tab)
	wd := m.WikiDraft(tab.Key)
	if wd.HasChanges() {
		t.Fatal("expected clean wiki draft to report no changes")
	}
	wd.Comments = "补充说明"
	if !wd.HasChanges() {
		t.Fatal("expected modified wiki draft to report changes")
	}
	m.CloseWikiEdit(tab.Key)
	if _, ok := m.WikiDrafts[tab.Key]; ok {
		t.Fatal("expected CloseWikiEdit to delete draft completely")
	}
}

func (*stub) UpdateJournal(context.Context, r.JournalRevision, string) error { return nil }
