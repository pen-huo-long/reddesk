//go:build dev && mock && vivahead

package ui

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/keymap"

	"reddesk/tools/mockserver"
)

func openMockWindow(t *testing.T) *headless.Session {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := mockserver.Start()
	t.Cleanup(s.Close)
	window, err := headless.Open(config(t.Context(), "", "", s.Client), nil, headless.Options{ReferenceText: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { window.Close() })
	return window
}

func TestTitlebarAndDashboard(t *testing.T) {
	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }
	click := func(label string) { t.Helper(); check(w.ClickLabel(label)) }

	// 1. 验证无边框自定义标题栏存在窗口控制按钮且默认打开工作台（含指派给我的问题与本周工时）
	expect("指派给我的问题")
	expect("本周工时")
	expect("7 h")
	expect("版本同步评审")
	for _, btn := range []string{"Minimize", "Maximize", "Close"} {
		if _, err := w.Locate(btn); err != nil {
			t.Fatalf("missing custom titlebar window control %q: %v", btn, err)
		}
	}
	if userHit, err := w.Locate("用户菜单"); err != nil {
		t.Fatalf("missing 用户菜单 hit: %v", err)
	} else if kind := w.PressAt(userHit.Bounds.X-20, userHit.Bounds.Y+userHit.Bounds.Height/2); kind != app.PressMove {
		t.Fatalf("expected custom titlebar empty space to be draggable (PressMove), got %v", kind)
	}

	// 2. 自定义模块增删与排序
	click("自定义模块")
	expect("工作台模块配置")
	click("+ 我创建的问题")
	expect("我创建的问题")
	click("移除 我创建的问题")
	click("完成自定义")

	// 3. 点击工作台中的工单打开对应阅读标签页
	click("#8042 网络重连后进度未更新")
	expect("任务属性")
}

func TestSearchCategoriesAndPresets(t *testing.T) {
	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }
	click := func(label string) { t.Helper(); check(w.ClickLabel(label)) }

	expect("本周工时")
	click("搜索")
	expect("尚未执行搜索")

	// 搜索关键词同时分类展示问题与 Wiki
	click("textfield:搜索")
	check(w.Type("网络"))
	click("button:搜索")
	expect("问题  1")
	expect("Wiki  1")
	click("Wiki  1")
	expect("恢复排障手册")
	click("问题  1")
	expect("网络重连后进度未更新")

	// 多选筛选 + 保存预设 + 钉到工作台 + 查询 + 跨重连持久化
	click("筛选")
	click("选择状态")
	click("处理中")
	click("新建")
	click("完成")
	click("保存预设")
	click("预设名称")
	check(w.Type("Today"))
	click("保存")
	expect("预设已保存")
	click("钉到工作台 Today")
	expect("已添加到工作台：Today")
	click("查询 Today")
	expect("网络重连后进度未更新")

	click("工作台")
	expect("预设：Today")

	// 头像菜单 -> 关于与更新 -> 断开连接与重连
	click("用户菜单")
	click("关于与更新")
	expect("关于与更新")
	click("返回")
	click("用户菜单")
	click("断开连接")
	expect("重新连接示例")
	click("重新连接示例")
	expect("预设：Today")
}

func TestTabsLifecycleAndCleanup(t *testing.T) {
	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }
	click := func(label string) { t.Helper(); check(w.ClickLabel(label)) }

	expect("本周工时")
	expect("网络重连后进度未更新")
	click("#8042 网络重连后进度未更新")
	expect("任务属性")

	// 点击关联任务 #8031 -> 新开标签页 -> Ctrl+W 关闭自动按 MRU 回到 #8042
	click("关联  3")
	click("子任务  #8031")
	expect("验证快照清理逻辑")
	if _, err := w.Locate("#8042 网络重连后进度未更新"); err != nil {
		t.Fatalf("#8042 tab should remain open: %v", err)
	}

	_, err := w.Driver().ShortcutChord(keymap.Primary, 'w')
	check(err)
	check(w.Frame())
	// 关闭 #8031 后应回到 #8042 且顶栏不再有 #8031，而是出现最近关闭按钮
	expect("父任务")
	expect("最近关闭 1")

	// Ctrl+Shift+T 恢复最近关闭的 #8031
	_, err = w.Driver().ShortcutChord(keymap.Primary|gfx.ModifierShift, 't')
	check(err)
	check(w.Frame())
	expect("验证快照清理逻辑")

	// 固定 #8042 标签后，中键点击无法关闭
	hit8042, err := w.Locate("#8042 网络重连后进度未更新")
	check(err)
	check(w.RightClick(hit8042.Bounds.X+hit8042.Bounds.Width/2, hit8042.Bounds.Y+hit8042.Bounds.Height/2))
	click("固定标签")
	hit8042, err = w.Locate("#8042 网络重连后进度未更新")
	check(err)
	check(w.Driver().ClickButton(hit8042.Bounds.X+hit8042.Bounds.Width/2, hit8042.Bounds.Y+hit8042.Bounds.Height/2, gfx.PointerButtonMiddle))
	check(w.Frame())
	if _, err := w.Locate("#8042 网络重连后进度未更新"); err != nil {
		t.Fatalf("pinned tab must not be closed by middle click: %v", err)
	}

	// 中键点击未固定的 #8031 可正常关闭
	hit8031, err := w.Locate("#8031 验证快照清理逻辑（并行备份与恢复场景中跨多个节点处理异常退出、任务取消和资源回收后的重试与状态刷新）")
	if err != nil {
		// 标题按长度截断或以匹配前缀定位，使用 snapshot 查找含 #8031 的 tab hit
		for _, h := range w.Snapshot().Hits {
			if h.Role == gfx.RoleTab && strings.HasPrefix(h.Label, "#8031") {
				hit8031 = h
				err = nil
				break
			}
		}
	}
	check(err)
	check(w.Driver().ClickButton(hit8031.Bounds.X+hit8031.Bounds.Width/3, hit8031.Bounds.Y+hit8031.Bounds.Height/2, gfx.PointerButtonMiddle))
	check(w.Frame())
	for _, h := range w.Snapshot().Hits {
		if h.Role == gfx.RoleTab && strings.HasPrefix(h.Label, "#8031") {
			t.Fatalf("unpinned tab #8031 should be closed by middle click")
		}
	}

	// 测试“清理全部未固定”
	hit8042, err = w.Locate("#8042 网络重连后进度未更新")
	check(err)
	check(w.RightClick(hit8042.Bounds.X+hit8042.Bounds.Width/2, hit8042.Bounds.Y+hit8042.Bounds.Height/2))
	click("清理全部未固定")
	for _, h := range w.Snapshot().Hits {
		if h.Role == gfx.RoleTab && h.Label == "我的工作台" {
			t.Fatalf("unpinned dashboard tab should be closed by cleanup")
		}
	}
}

func TestRichReadingAndDetails(t *testing.T) {
	origOpen := openExternalURL
	var openedURL string
	openExternalURL = func(raw string) error {
		openedURL = raw
		return nil
	}
	t.Cleanup(func() { openExternalURL = origOpen })

	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }
	check(w.Expect("text", "网络重连后进度未更新", "within", "3000"))
	check(w.ClickLabel("#8042 网络重连后进度未更新"))
	expect("任务属性")

	// 浏览器打开按钮
	check(w.ClickLabel("浏览器打开"))
	if !strings.HasSuffix(openedURL, "/issues/8042") {
		t.Fatalf("openedURL = %q, want suffix /issues/8042", openedURL)
	}

	// 1. 验证两张内联图片（包含 !{width: 334px}.clipboard-202612021115-udogd.png!）均已解码渲染
	check(w.WaitFor(func(snapshot app.Snapshot) bool {
		var sawProgress, sawClipboard bool
		for _, l := range snapshot.Labels {
			if l.BitmapWidth == 280 && l.BitmapHeight == 12 {
				sawProgress = true
			}
			if l.BitmapWidth == 160 && l.BitmapHeight == 20 {
				sawClipboard = true
			}
		}
		return sawProgress && sawClipboard
	}, 3*time.Second))

	// 2. 验证任务卡片与任务属性第二列 X 坐标完全对齐
	snap := w.Snapshot()
	findTextX := func(val string) float32 {
		for _, tx := range snap.Texts {
			if tx.Value == val {
				return tx.Bounds.X
			}
		}
		t.Fatalf("text %q not found in snapshot", val)
		return 0
	}
	xAssignee := findTextX("指派给")
	xDue := findTextX("截止日期")
	if math.Abs(float64(xAssignee-xDue)) > 0.5 {
		t.Fatalf("second column not aligned: 指派给 X=%v, 截止日期 X=%v", xAssignee, xDue)
	}

	// 3. 验证 <pre><code class="shell"> 代码块已渲染出内容（无原始 HTML 标签）
	expect("echo \"hello reddesk\"")
	for _, tx := range snap.Texts {
		if strings.Contains(tx.Value, "<pre>") || strings.Contains(tx.Value, "<code") {
			t.Fatalf("raw HTML code tag leaked: %q", tx.Value)
		}
	}

	// 4. 验证富文本区可拖拽选中并通过 Primary+C 复制
	var targetRect gfx.Rect
	for _, tx := range snap.Texts {
		if strings.Contains(tx.Value, "断线重连后进度仍停留在") {
			targetRect = tx.Bounds
			break
		}
	}
	if targetRect.Width == 0 {
		t.Fatalf("target description line not found")
	}
	check(w.Press(targetRect.X+2, targetRect.Y+targetRect.Height/2))
	check(w.Move(targetRect.X+targetRect.Width-2, targetRect.Y+targetRect.Height/2))
	check(w.Release(targetRect.X+targetRect.Width-2, targetRect.Y+targetRect.Height/2))
	check(w.Frame())
	w.Driver().SetClipboard("")
	_, err := w.Driver().ShortcutChord(keymap.Primary, 'c')
	check(err)
	check(w.Frame())
	if got := w.Driver().Clipboard(); !strings.Contains(got, "断线重连") {
		t.Fatalf("rich selection copy got %q, want substring 断线重连", got)
	}

	// 5. 验证评论栏默认仅看评论、支持展开动态且存在右侧滚动条
	check(w.ClickLabel("评论  7"))
	expect("请在演示环境验证。")
	check(w.Resize(1000, 640))
	if _, err := w.Locate("Vertical scrollbar"); err != nil {
		t.Fatalf("expected Vertical scrollbar in 评论 tab: %v", err)
	}
	check(w.Resize(1280, 850))
	for _, tx := range w.Snapshot().Texts {
		if strings.Contains(tx.Value, "status_id") {
			t.Fatalf("activity field change should be hidden by default")
		}
	}
	check(w.ClickLabel("展开动态 (8)"))
	expect("status_id")

	// 6. 验证关联栏分栏展示父任务 / 子任务 / 相关任务及标题
	check(w.ClickLabel("关联  3"))
	expect("父任务")
	expect("增加备份一致性检查")
	expect("子任务 (1)")
	expect("相关任务 (1)")
	expect("资源池筛选异常")

	// 7. 验证原文切换与附件页
	check(w.ClickLabel("原文"))
	check(w.ClickLabel("详情"))
	expect("!{width: 80%}progress.png(进度)!")
	check(w.ClickLabel("原文"))
	check(w.ClickLabel("附件  3"))
	expect("progress.png")
	expect("clipboard-202612021115-udogd.png")
}
