//go:build dev && mock && vivahead

package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	r "reddesk/internal/redmine"
	"reddesk/internal/store"
	"reddesk/internal/workbench"
)

func TestIssueListEntryAndFilterURL(t *testing.T) {
	m, w := openMockModelWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }

	expect("指派给我的问题")

	// 1. 点击顶部「问题列表」入口打开默认独立列表页
	check(w.ClickLabel("问题列表"))
	expect("过滤器")
	expect("增加过滤器")
	expect("已载入 4 项")
	expect("网络重连后进度未更新")
	for _, label := range []string{"新建列表", "刷新", "浏览器打开"} {
		if _, err := w.Locate(label); err != nil {
			t.Fatalf("missing issue list icon button %q: %v", label, err)
		}
	}

	// 右键「浏览器打开」显示「复制链接」
	extHit, err := w.Locate("浏览器打开")
	check(err)
	check(w.Driver().ClickButton(extHit.Bounds.X+extHit.Bounds.Width/2, extHit.Bounds.Y+extHit.Bounds.Height/2, gfx.PointerButtonSecondary))
	check(w.Frame())
	expect("复制链接")
	check(w.ClickLabel("复制链接"))
	expect("已复制链接")
	// 断言 Toast 位于标题栏下方水平居中位置
	if toastHit, lerr := w.Locate("已复制链接"); lerr == nil {
		if toastHit.Bounds.Y < titlebarHeight || toastHit.Bounds.Y > titlebarHeight+60 {
			t.Fatalf("expected toast near top below titlebar, got Y=%v", toastHit.Bounds.Y)
		}
	}

	active := m.ActiveTab()
	if active == nil || active.Kind != workbench.TabIssueList {
		t.Fatalf("expected active TabIssueList, got %+v", active)
	}
	defaultTabKey := active.Key

	// 2. 通过外部链接入口打开带多单号和 status_id=* 的筛选 URL
	listURL := m.MediaClient().Base() + "/issues?set_filter=1&sort=id%3Adesc&status_id=%2A&f%5B%5D=status_id&op%5Bstatus_id%5D=%2A&f%5B%5D=issue_id&op%5Bissue_id%5D=%3D&v%5Bissue_id%5D%5B%5D=8042%2C7994"
	m.handleExternalURL(listURL)
	check(w.Frame())
	expect("恢复任务事件重复")
	expect("已载入 2 项")

	listTab := m.ActiveTab()
	if listTab == nil || listTab.Kind != workbench.TabIssueList || listTab.Key == defaultTabKey {
		t.Fatalf("expected a new independent TabIssueList, got %+v", listTab)
	}
	if !strings.Contains(listTab.Title, "8042") || !strings.Contains(listTab.Title, "7994") {
		t.Fatalf("unexpected list tab title: %q", listTab.Title)
	}
	if len(listTab.ListBucket.Rows) != 2 {
		t.Fatalf("expected exactly 2 issues (8042, 7994), got %d: %+v", len(listTab.ListBucket.Rows), listTab.ListBucket.Rows)
	}

	// 3. 再次打开相同 URL 应复用原标签页，不重复新建
	tabsBefore := len(m.Tabs)
	m.handleExternalURL(listURL)
	check(w.Frame())
	if len(m.Tabs) != tabsBefore || m.ActiveTab().Key != listTab.Key {
		t.Fatalf("expected reusing existing list tab, before=%d after=%d active=%s want=%s", tabsBefore, len(m.Tabs), m.ActiveTab().Key, listTab.Key)
	}

	// 4. 在列表页点开一条工单，验证详情页「浏览器打开」右键「复制链接」，再 Alt+Left 后退回列表页
	check(w.ClickLabel("#7994"))
	expect("重连时去重")
	if m.ActiveTab().Kind != workbench.TabIssue || m.ActiveTab().Row.ID != 7994 {
		t.Fatalf("expected issue #7994 tab, got %+v", m.ActiveTab())
	}
	detailExtHit, err := w.Locate("浏览器打开")
	check(err)
	check(w.Driver().ClickButton(detailExtHit.Bounds.X+detailExtHit.Bounds.Width/2, detailExtHit.Bounds.Y+detailExtHit.Bounds.Height/2, gfx.PointerButtonSecondary))
	check(w.Frame())
	expect("复制链接")
	check(w.ClickLabel("复制链接"))
	expect("已复制链接")
	check(w.Driver().Key(gfx.KeyLeft, gfx.ModifierAlt))
	check(w.Frame())
	check(w.WaitFor(func(snap app.Snapshot) bool {
		return m.ActiveTab() != nil && m.ActiveTab().Key == listTab.Key
	}, 3*time.Second))

	// 5. 动态添加主题过滤器并应用，验证结果收敛
	listTab.ListDraft.Filters = append(listTab.ListDraft.Filters, r.IssueListFilter{
		Field: "subject", Op: "~", Values: []string{"重复"}, Enabled: true,
	})
	m.ApplyIssueList(listTab.Key, listTab.ListDraft)
	check(w.Frame())
	expect("已载入 1 项")
	if len(listTab.ListBucket.Rows) != 1 || listTab.ListBucket.Rows[0].ID != 7994 {
		t.Fatalf("expected only #7994 after subject filter, got %+v", listTab.ListBucket.Rows)
	}

	// 6. 关闭并恢复列表标签页，以及更新重启快照保存/恢复
	m.closeTab(listTab.Key, false)
	if len(m.ClosedTabs) == 0 || m.ClosedTabs[0].Kind != workbench.TabIssueList {
		t.Fatalf("expected closed list tab recorded, got %+v", m.ClosedTabs)
	}
	reopened := m.ReopenClosed(0)
	check(w.Frame())
	if reopened == nil || reopened.Kind != workbench.TabIssueList {
		t.Fatalf("expected reopened TabIssueList, got %+v", reopened)
	}

	// 验证更新重启标签页保存与恢复
	if err := m.SaveTabsForUpdate(); err != nil {
		t.Fatalf("SaveTabsForUpdate failed: %v", err)
	}
	if _, ok := store.ConsumeUpdateTabs("mock", m.UserID); !ok {
		t.Fatal("expected saved update tabs to include TabIssueList")
	}
}
