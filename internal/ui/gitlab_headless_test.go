//go:build dev && mock && vivahead

package ui

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	r "reddesk/internal/redmine"
)

func TestGitLabIntegration(t *testing.T) {
	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }
	click := func(label string) { t.Helper(); check(w.ClickLabel(label)) }

	expect("指派给我的问题")
	expect("网络重连后进度未更新")
	click("#8042 网络重连后进度未更新")
	expect("相关的 MRs (2)")
	check(w.Expect("exists", "打开分支流水线 8042-1001", "within", "3000"))
	check(w.Scroll(gfx.ScrollEvent{X: 600, Y: 400, DeltaY: 500}))
	check(w.Frame())
	if _, err := w.Locate("打开 MR 流水线 1001"); err != nil {
		// 若首屏滚动未进入视口，再向下滚动一次
		check(w.Scroll(gfx.ScrollEvent{X: 600, Y: 400, DeltaY: 600}))
		check(w.Frame())
		if _, err2 := w.Locate("打开 MR 流水线 1001"); err2 != nil {
			t.Fatalf("missing MR pipeline icon button: %v", err2)
		}
	}
	joined := strings.Join(w.Texts(), " ")
	for _, forbidden := range []string{"相关的流水线", "指派:", "审:"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("unexpected label %q in detail view: %s", forbidden, joined)
		}
	}

	// 打开「关联 MR」聚合弹窗（主任务 #8042 + 子任务 #8031）
	click("关联 MR")
	expect("关联 MR  #8042")
	expect("全部 4")
	expect("Open 3")
	expect("Merged 1")
	expect("可合并 (1)")
	expect("评论未解决 (1)")

	// 切换二级筛选并触发导出
	click("二级筛选 可合并 (1)")
	expect("已指派处理人、非 DRAFT 且所有评论已解决的 MR")
	click("导出 MR 列表")
	expect("已复制!")

	// 切换「评论未解决」子筛选
	click("二级筛选 评论未解决 (1)")
	expect("有评论意见未解决，待作者处理的 MR")

	// 切换到「全部」按工单分组视图
	click("筛选状态 全部 4")
	expect("#8042 网络重连后进度未更新")
	expect("#8031 验证快照清理逻辑（并行备份与恢复场景中跨多个节点处理异常退出、任务取消和资源回收后的重试与状态刷新）")

	// 按 Esc 关闭弹窗
	check(w.Keys("escape"))
	check(w.Frame())

	// 打开「关联 MR」-> 点击「设置」跳转「GitLab 集成」测试连接
	click("关联 MR")
	expect("关联 MR  #8042")
	click("打开 GitLab 设置")
	expect("GitLab 实例地址")
	expect("默认项目")
	click("测试连接")
	expect("连接成功：林舟 (linzhou)")
}

func TestDashboardMyMRsWidget(t *testing.T) {
	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }
	click := func(label string) { t.Helper(); check(w.ClickLabel(label)) }

	expect("指派给我的问题")
	click("自定义布局")
	click("+ 添加模块")
	click("我的 MR")
	click("完成自定义")

	expect("我的 MR")
	expect("与我相关 3")
	expect("我创建的 1")
	expect("指派给我 2")
	expect("待我审阅 0")
	expect("#8042 修复网络重连后进度未更新")
	check(w.Expect("exists", "工作台 MR 流水线 1001", "within", "3000"))
	check(w.Expect("exists", "跳转工单 #8042 (MR 1001)", "within", "3000"))

	// 切换标题右侧平铺筛选（零网络请求）
	click("筛选 MR 我创建的")
	expect("#8031 Draft: 清理任务退出句柄")
	click("筛选 MR 待我审阅")
	expect("当前分类下暂无待处理的 MR")
	click("筛选 MR 与我相关")
	expect("#8042 修复网络重连后进度未更新")

	// 点击标题右侧轻量 #8042 跳转到对应工单，并验证正文原位渲染分支 MR 模块且无重复芯片条
	click("跳转工单 #8042 (MR 1001)")
	expect("相关的 MRs (2)")
	check(w.Expect("exists", "打开正文分支 MR feature/demo-8042 (描述-1-1)", "within", "3000"))
	if _, err := w.Locate("打开芯片流水线 desc-1001"); err == nil {
		t.Fatal("expected duplicate branch chip strip under description to be removed")
	}
	joined := strings.Join(w.Texts(), " ")
	for _, forbidden := range []string{"相关的流水线", "指派:", "审:"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("unexpected label %q in detail view: %s", forbidden, joined)
		}
	}
}

func TestBranchMRList(t *testing.T) {
	m, w := openMockModelWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(w.Expect("text", "网络重连后进度未更新", "within", "3000"))
	check(w.ClickLabel("#8042 网络重连后进度未更新"))
	check(w.Expect("text", "相关的 MRs (2)", "within", "3000"))
	tab := m.ActiveTab()
	tab.Issue.Description = "* *修复* #8031：feature/demo-8042\n* feature/demo-8042\n# 第一步\n# 核对 feature/demo-8042\n# 第三步"
	for range 5 {
		check(w.Frame())
	}
	check(w.Expect("exists", "打开正文分支 MR feature/demo-8042 (描述-0-1)", "within", "1000"))
	docs := m.viewState(tab.Key).read.docs
	for id, label := range map[string]string{"描述-p0-t0": "打开正文分支 MR feature/demo-8042 (描述-0-1)", "描述-p1-t0": "打开正文分支 MR feature/demo-8042 (描述-1-1)"} {
		button, err := w.Locate(label)
		check(err)
		doc := docs[id]
		if doc == nil {
			t.Fatalf("missing prefix %s", id)
		}
		end, ok := doc.CaretAt(doc.TextLen())
		if !ok || button.Bounds.X < end.X || button.Bounds.Y >= end.Y+end.Height || end.Y >= button.Bounds.Y+button.Bounds.Height {
			t.Fatalf("MR detached from %s: end=%+v button=%+v width=%f", id, end, button.Bounds, doc.inlineWidth)
		}
	}
	for id, prefix := range map[string]string{"描述-p0-t0": "- **修复**", "描述-p1-t0": "- ", "描述-p3-t0": "2. 核对", "描述-p4": "3. 第三步"} {
		doc := docs[id]
		if doc == nil {
			t.Errorf("missing formatted document %s", id)
			continue
		}
		if !strings.HasPrefix(doc.Source, prefix) {
			t.Errorf("%s: got %q, want prefix %q", id, doc.Source, prefix)
		}
	}
}

func TestRelationDefaults(t *testing.T) {
	m, w := openMockModelWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(w.Expect("text", "网络重连后进度未更新", "within", "3000"))
	check(w.ClickLabel("#8042 网络重连后进度未更新"))
	check(w.Expect("text", "检查列表", "within", "3000"))
	tab := m.ActiveTab()
	st := m.viewState(tab.Key)
	tab.Issue.Children = nil
	tab.Issue.Relations = make([]r.Relation, 6)
	for i := range tab.Issue.Relations {
		tab.Issue.Relations[i].To = 9000 + i
	}
	st.relInitIssueID = 0
	check(w.Frame())
	if !st.childrenOpen || !st.relationsOpen {
		t.Fatal("empty and long sections must both open by default")
	}
	st.childrenOpen, st.relationsOpen = false, false
	check(w.Frame())
	if st.childrenOpen || st.relationsOpen {
		t.Fatal("lost manual collapse")
	}
}

func TestDragAcrossBranchAndTable(t *testing.T) {
	m, w := openMockModelWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(w.Expect("text", "网络重连后进度未更新", "within", "3000"))
	check(w.ClickLabel("#8042 网络重连后进度未更新"))
	check(w.Expect("text", "相关的 MRs (2)", "within", "3000"))
	tab := m.ActiveTab()
	tab.Issue.Description = "起始段落\n* 修复 feature/demo-8042 后验证\n|_. 名称|_. 状态|\n|模块|通过|\n结束段落"
	for range 6 {
		check(w.Frame())
	}
	var start, end gfx.Point
	for _, tx := range w.Snapshot().Texts {
		b := tx.Bounds
		if strings.Contains(tx.Value, "起始段落") {
			start = gfx.Point{X: b.X + 1, Y: b.Y + b.Height/2}
		}
		if strings.Contains(tx.Value, "结束段落") {
			end = gfx.Point{X: b.X + b.Width - 1, Y: b.Y + b.Height/2}
		}
	}
	if start.Y == 0 || end.Y == 0 {
		t.Fatal("missing endpoints")
	}
	for range 2 {
		check(w.Press(start.X, start.Y))
		check(w.Move(end.X, end.Y))
		check(w.Release(end.X, end.Y))
		check(w.Frame())
		w.Driver().SetClipboard("")
		_, err := w.Driver().ShortcutChord(keymap.Primary, 'c')
		check(err)
		check(w.Frame())
		got := w.Driver().Clipboard()
		if got != "起始段落\n修复 feature/demo-8042 后验证\n名称\t状态\n模块\t通过\n结束段落" {
			t.Fatalf("cross-block copy: %q", got)
		}
		start, end = end, start
	}
}
