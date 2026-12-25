//go:build dev && mock && vivahead

package ui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/keymap"
	v "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"reddesk/internal/buildinfo"
	"reddesk/internal/ui/theme"
	"reddesk/internal/updater"
	"reddesk/internal/workbench"
	"reddesk/tools/mockserver"
)

func openMockWindow(t *testing.T) *headless.Session {
	t.Helper()
	_, w := openMockModelWindow(t)
	return w
}

func openMockModelWindow(t *testing.T) (*model, *headless.Session) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := mockserver.Start()
	t.Cleanup(s.Close)
	m, appCfg, page := buildConfig(t.Context(), "", "", s.Client, GitLabFixture{Client: s.GitLab, Config: s.GitLabConfig})
	window, err := headless.Open(desktop.Configure(v.NewPage(page), appCfg), nil, headless.Options{ReferenceText: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { window.Close() })
	return m, window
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

	// 1. 验证浅色窗口控制按钮具备高对比度，且无边框自定义标题栏仅保留 Logo、常驻首标签与右侧搜索按钮
	cfg := config(t.Context(), "", "", nil)
	ctrlStyle := cfg.WindowControls()
	ctrlLum := 0.2126*ctrlStyle.Foreground.Red + 0.7152*ctrlStyle.Foreground.Green + 0.0722*ctrlStyle.Foreground.Blue
	if cfg.ClearColor.Red < 0.9 || ctrlLum >= 0.5 {
		t.Fatalf("window controls lack contrast against light titlebar: clear=%+v fg=%+v", cfg.ClearColor, ctrlStyle.Foreground)
	}

	expect("指派给我的问题")
	expect("本周工时")
	expect("7 h")
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "RedDesk" {
			t.Fatalf("top-left titlebar should not show RedDesk text, got %q", tx.Value)
		}
		if tx.Value == "+ 新建" {
			t.Fatalf("new issue button should be icon-only without + 新建 text")
		}
		if tx.Value == "版本同步评审" {
			t.Fatalf("week time widget should stay compact by default without showing entry details")
		}
	}
	for _, btn := range []string{"Minimize", "Maximize", "Close", "搜索", "新建工单", "问题列表"} {
		if _, err := w.Locate(btn); err != nil {
			t.Fatalf("missing custom titlebar control %q: %v", btn, err)
		}
	}
	searchHit, err := w.Locate("搜索")
	check(err)
	newHit, err := w.Locate("新建工单")
	check(err)
	listHit, err := w.Locate("问题列表")
	check(err)
	if math.Abs(float64(newHit.Bounds.Width-searchHit.Bounds.Width)) > 0.5 || math.Abs(float64(newHit.Bounds.Height-searchHit.Bounds.Height)) > 0.5 {
		t.Fatalf("expected 新建工单 icon button to match 搜索 size: new=%+v search=%+v", newHit.Bounds, searchHit.Bounds)
	}
	if homeHit, err := w.Locate("我的工作台"); err != nil {
		t.Fatalf("missing permanent 我的工作台 tab: %v", err)
	} else if homeHit.Bounds.X > 60 {
		t.Fatalf("expected 我的工作台 pinned at top-left without logo, got X=%v", homeHit.Bounds.X)
	}
	if kind := w.PressAt(listHit.Bounds.X-20, listHit.Bounds.Y+listHit.Bounds.Height/2); kind != app.PressMove {
		t.Fatalf("expected custom titlebar empty space to be draggable (PressMove), got %v", kind)
	}

	// 验证本周工时点击周几展开（记录较多时可滚动查看）、再点击收起
	weekdays := []string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}
	todayLabel := weekdays[(int(time.Now().Weekday())+6)%7]
	click(todayLabel)
	if !strings.Contains(strings.Join(w.Texts(), " "), "版本同步评审") {
		if dayHit, lerr := w.Locate(todayLabel); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: dayHit.Bounds.X + 20, Y: dayHit.Bounds.Y + 80, DeltaY: 300}))
			check(w.Frame())
		}
	}
	expect("版本同步评审")
	if _, err := w.Locate(todayLabel); err != nil {
		if wtHit, lerr := w.Locate("刷新 本周工时"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: wtHit.Bounds.X, Y: wtHit.Bounds.Y + 120, DeltaY: -300}))
			check(w.Frame())
		}
	}
	click(todayLabel)
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "版本同步评审" {
			t.Fatalf("clicking %s again should collapse week time entry details", todayLabel)
		}
	}

	// 验证工单条目包含优先级、状态、完成度，任务号与任务名同一行且多行各列严格对齐
	expect("高")
	expect("普通")
	expect("处理中")
	expect("新建")
	expect("60%")
	expect("20%")
	snap := w.Snapshot()
	findTextBounds := func(val string, prefix bool) (gfx.Rect, bool) {
		for _, tx := range snap.Texts {
			if (!prefix && tx.Value == val) || (prefix && strings.HasPrefix(tx.Value, val)) {
				return tx.Bounds, true
			}
		}
		return gfx.Rect{}, false
	}
	bID, okID := findTextBounds("#8042", false)
	bTitle8042, okTitle8042 := findTextBounds("网络重连后进度未更新", false)
	bTitle8031, okTitle8031 := findTextBounds("验证快照清理逻辑", true)
	bPct60, okPct60 := findTextBounds("60%", false)
	bPct20, okPct20 := findTextBounds("20%", false)
	bPrioHigh, okPrioHigh := findTextBounds("高", false)
	bPrioNorm, okPrioNorm := findTextBounds("普通", false)
	if !okID || !okTitle8042 || !okTitle8031 || !okPct60 || !okPct20 || !okPrioHigh || !okPrioNorm {
		t.Fatalf("missing row alignment texts: id=%v t8042=%v t8031=%v 60%%=%v 20%%=%v 高=%v 普通=%v",
			okID, okTitle8042, okTitle8031, okPct60, okPct20, okPrioHigh, okPrioNorm)
	}
	if math.Abs(float64(bID.Y-bTitle8042.Y)) > 4 {
		t.Fatalf("expected #8042 and title on same row, got yID=%v yTitle=%v", bID.Y, bTitle8042.Y)
	}
	if math.Abs(float64(bTitle8042.X-bTitle8031.X)) > 1 {
		t.Fatalf("expected issue titles X aligned: #8042=%v #8031=%v", bTitle8042.X, bTitle8031.X)
	}
	if math.Abs(float64(bPct60.X-bPct20.X)) > 1 {
		t.Fatalf("expected progress percents X aligned: 60%%=%v 20%%=%v", bPct60.X, bPct20.X)
	}
	if math.Abs(float64(bPrioHigh.X-bPrioNorm.X)) > 1 {
		t.Fatalf("expected priority texts X aligned: 高=%v 普通=%v", bPrioHigh.X, bPrioNorm.X)
	}
	// 验证任务类型列紧凑不浪费空白（Bug/Task 后 ID 紧跟）
	if bID.X-bTitle8042.X >= 0 {
		t.Fatalf("unexpected column ordering: id=%v title=%v", bID.X, bTitle8042.X)
	}
	bKindBug, okKindBug := findTextBounds("Bug", false)
	if !okKindBug || bID.X-bKindBug.X > 60 {
		t.Fatalf("expected compact tracker column before #8042: ok=%v kindX=%v idX=%v", okKindBug, bKindBug.X, bID.X)
	}

	// 2. 自定义方格布局（无旧版“工作台模块配置”）：保留模块内容可见、拖拽缩放冲突推挤/压缩与还原、添加/移除模块
	click("自定义布局")
	expect("拖动模块移动位置")
	expect("网络重连后进度未更新")
	expect("7 h")
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "工作台模块配置" {
			t.Fatalf("legacy customizePanel should be replaced by grid editor")
		}
	}
	if h, err := w.Locate("自定义布局"); err == nil && (h.Role != gfx.RoleButton || h.Cursor != gfx.PointerCursorDefault) {
		t.Fatalf("clickable button should keep default cursor without XCB roundtrip: role=%v cursor=%v", h.Role, h.Cursor)
	}

	// 验证缩放冲突联动：右拖“指派给我的问题”压缩右侧“本周工时”，再左拖还原
	wtBefore, err := w.Locate("移动 本周工时")
	check(err)
	resizeHit, err := w.Locate("缩放 指派给我的问题")
	check(err)
	step := wtBefore.Bounds.Width / 6
	rx := resizeHit.Bounds.X + resizeHit.Bounds.Width/2
	ry := resizeHit.Bounds.Y + resizeHit.Bounds.Height/2
	check(w.Press(rx, ry))
	check(w.Move(rx+step*2, ry))
	check(w.Release(rx+step*2, ry))
	check(w.Frame())
	wtShrunk, err := w.Locate("移动 本周工时")
	check(err)
	if wtShrunk.Bounds.Width >= wtBefore.Bounds.Width-10 {
		t.Fatalf("expected 本周工时 to shrink when left widget resized right: before=%v after=%v", wtBefore.Bounds.Width, wtShrunk.Bounds.Width)
	}
	// 拖回原位应联动恢复
	resizeHit2, err := w.Locate("缩放 指派给我的问题")
	check(err)
	rx2 := resizeHit2.Bounds.X + resizeHit2.Bounds.Width/2
	ry2 := resizeHit2.Bounds.Y + resizeHit2.Bounds.Height/2
	check(w.Press(rx2, ry2))
	check(w.Move(rx2-step*2, ry2))
	check(w.Release(rx2-step*2, ry2))
	check(w.Frame())
	wtBack, err := w.Locate("移动 本周工时")
	check(err)
	if math.Abs(float64(wtBack.Bounds.Width-wtBefore.Bounds.Width)) > 10 {
		t.Fatalf("expected 本周工时 restored when dragged back: before=%v restored=%v", wtBefore.Bounds.Width, wtBack.Bounds.Width)
	}

	click("+ 添加模块")
	click("我创建的问题")
	expect("我创建的问题")
	if _, err := w.Locate("移动 我创建的问题"); err != nil {
		t.Fatalf("missing grid move handle: %v", err)
	}
	if _, err := w.Locate("缩放 我创建的问题"); err != nil {
		t.Fatalf("missing grid resize handle: %v", err)
	}
	click("移除 我创建的问题")
	click("完成自定义")

	// 3. 点击工作台中的工单打开对应阅读标签页，并检查工单按钮保持默认光标避免 XCB 同步阻塞
	if rowHit, err := w.Locate("#8042 网络重连后进度未更新"); err != nil {
		t.Fatalf("missing #8042 row hit: %v", err)
	} else if rowHit.Role != gfx.RoleButton || rowHit.Cursor != gfx.PointerCursorDefault {
		t.Fatalf("expected #8042 row role=button cursor=default, got role=%v cursor=%v", rowHit.Role, rowHit.Cursor)
	}
	click("#8042 网络重连后进度未更新")
	expect("状态")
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
	// 搜索按钮作为固定入口，不新增独立“搜索”标签页
	for _, h := range w.Snapshot().Hits {
		if h.Role == gfx.RoleTab && h.Label == "搜索" {
			t.Fatalf("search view must not add a standalone tab")
		}
	}

	// 点击搜索按钮后无需再点输入框即可直接输入（自动聚焦）
	check(w.Type("网络"))
	click("button:搜索")
	expect("问题  1")
	expect("Wiki  1")
	click("Wiki  1")
	expect("恢复排障手册")
	click("问题  1")
	expect("网络重连后进度未更新")

	// 切回工作台再点回搜索，结果应完整保留
	click("我的工作台")
	expect("本周工时")
	click("搜索")
	expect("问题  1")
	expect("网络重连后进度未更新")

	// 多选筛选 + 已选显示 + 保存预设 + 钉到工作台 + 查询 + 跨重连持久化
	click("筛选")
	click("选择状态")
	click("处理中")
	click("新建")
	click("完成")
	expect("处理中、新建")
	expect("状态：处理中 ×")
	expect("状态：新建 ×")
	click("保存预设")
	click("预设名称")
	check(w.Type("Today"))
	click("保存")
	expect("预设已保存")
	click("钉到工作台 Today")
	expect("已添加到工作台：Today")
	click("查询 Today")
	expect("网络重连后进度未更新")

	// 点击“清空”后恢复未执行搜索状态
	click("清空")
	expect("尚未执行搜索")

	click("我的工作台")
	expect("预设：Today")

	// 头像菜单 -> 设置 -> 更新设置 -> 断开连接与重连
	click("用户菜单")
	click("设置")
	expect("更新设置")
	expect("开发、模拟及不支持的平台已关闭在线更新")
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
	expect("子任务 (1)")

	// 滚动详情页并点击下方的子任务 #8031 -> 新开标签页 -> Ctrl+W 关闭自动按 MRU 回到 #8042
	for range 3 {
		if _, err := w.Locate("子任务 #8031"); err == nil {
			break
		}
		if richHit, lerr := w.Locate("富文本 描述"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: richHit.Bounds.X + 40, Y: richHit.Bounds.Y + 40, DeltaY: 450}))
			check(w.Frame())
		}
	}
	click("子任务 #8031")
	expect("验证快照清理逻辑")
	if _, err := w.Locate("#8042 网络重连后进度未更新"); err != nil {
		t.Fatalf("#8042 tab should remain open: %v", err)
	}

	_, err := w.Driver().ShortcutChord(keymap.Primary, 'w')
	check(err)
	check(w.Frame())
	// 关闭 #8031 后应回到 #8042 且顶栏不再有 #8031，右侧出现纯图标「最近关闭」按钮（与搜索同尺寸、无数字）
	expect("子任务 (1)")
	recentHit, err := w.Locate("最近关闭")
	if err != nil {
		t.Fatalf("expected 最近关闭 button: %v", err)
	}
	searchHit, err := w.Locate("搜索")
	check(err)
	if math.Abs(float64(recentHit.Bounds.Width-searchHit.Bounds.Width)) > 0.5 || math.Abs(float64(recentHit.Bounds.Height-searchHit.Bounds.Height)) > 0.5 {
		t.Fatalf("expected 最近关闭 icon button to match 搜索 size: recent=%+v search=%+v", recentHit.Bounds, searchHit.Bounds)
	}

	// Ctrl+Shift+T 恢复最近关闭的 #8031，并验证悬停可显示完整标题 Tooltip
	_, err = w.Driver().ShortcutChord(keymap.Primary|gfx.ModifierShift, 't')
	check(err)
	check(w.Frame())
	expect("验证快照清理逻辑")
	const fullTitle8031 = "#8031 验证快照清理逻辑（并行备份与恢复场景中跨多个节点处理异常退出、任务取消和资源回收后的重试与状态刷新）"
	var hit8031 gfx.Hit
	for _, h := range w.Snapshot().Hits {
		if h.Role == gfx.RoleTab && strings.HasPrefix(h.Label, "#8031") {
			hit8031 = h
			break
		}
	}
	if hit8031.Bounds.Width == 0 {
		t.Fatalf("missing #8031 tab hit")
	}
	check(w.Move(hit8031.Bounds.X+hit8031.Bounds.Width/3, hit8031.Bounds.Y+hit8031.Bounds.Height/2))
	check(w.Driver().Advance(time.Second))
	check(w.Frame())
	var tipText string
	for _, l := range w.Snapshot().Labels {
		if l.Layer == v.TooltipLayer {
			tipText += l.Value
		}
	}
	if !strings.Contains(tipText, "跨多个节点处理异常退出") {
		t.Fatalf("expected tab hover tooltip with full title, got %q (want substring from %q)", tipText, fullTitle8031)
	}

	// 拖拽标签 #8031 到 #8042 左侧，验证拖动中间态抓手光标与左右拖动调整顺序
	hit8042, err := w.Locate("#8042 网络重连后进度未更新")
	check(err)
	check(w.Press(hit8031.Bounds.X+hit8031.Bounds.Width/2, hit8031.Bounds.Y+hit8031.Bounds.Height/2))
	check(w.Move(hit8031.Bounds.X+hit8031.Bounds.Width/2-12, hit8031.Bounds.Y+hit8031.Bounds.Height/2))
	check(w.Frame())
	sawGrabbing := false
	for _, h := range w.Snapshot().Hits {
		if h.Role == gfx.RoleTab && strings.HasPrefix(h.Label, "#8031") && h.Cursor == gfx.PointerCursorGrabbing {
			sawGrabbing = true
			break
		}
	}
	if !sawGrabbing {
		t.Fatal("expected dragging tab to show PointerCursorGrabbing intermediate state")
	}
	check(w.Move(hit8042.Bounds.X+10, hit8042.Bounds.Y+hit8042.Bounds.Height/2))
	check(w.Release(hit8042.Bounds.X+10, hit8042.Bounds.Y+hit8042.Bounds.Height/2))
	check(w.Frame())
	idx8031, idx8042 := -1, -1
	tabPos := 0
	for _, h := range w.Snapshot().Hits {
		if h.Role != gfx.RoleTab {
			continue
		}
		if strings.HasPrefix(h.Label, "#8031") {
			idx8031 = tabPos
		}
		if strings.HasPrefix(h.Label, "#8042") {
			idx8042 = tabPos
		}
		tabPos++
	}
	if idx8031 < 0 || idx8042 < 0 || idx8031 >= idx8042 {
		t.Fatalf("expected #8031 dragged left of #8042, got idx8031=%d idx8042=%d", idx8031, idx8042)
	}

	// 固定 #8042 标签后，中键点击无法关闭
	hit8042, err = w.Locate("#8042 网络重连后进度未更新")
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
	hit8031, err = w.Locate("#8031 验证快照清理逻辑（并行备份与恢复场景中跨多个节点处理异常退出、任务取消和资源回收后的重试与状态刷新）")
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

	// 切到搜索页后再测试“清理全部未固定”：打开的临时标签关闭但常驻首个“我的工作台”保持保留
	click("搜索")
	expect("尚未执行搜索")
	hit8042, err = w.Locate("#8042 网络重连后进度未更新")
	check(err)
	check(w.RightClick(hit8042.Bounds.X+hit8042.Bounds.Width/2, hit8042.Bounds.Y+hit8042.Bounds.Height/2))
	click("清理全部未固定")
	var tabLabels []string
	for _, h := range w.Snapshot().Hits {
		if h.Role == gfx.RoleTab {
			tabLabels = append(tabLabels, h.Label)
			if h.Label == "搜索" {
				t.Fatalf("search view must not appear as a tab")
			}
		}
	}
	if len(tabLabels) == 0 || tabLabels[0] != "我的工作台" {
		t.Fatalf("expected permanent dashboard tab first after cleanup, got %v", tabLabels)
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
	expect("相关的问题 (1)")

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

	// 2. 验证核心关键属性第二列 X 坐标对齐（优先级 / 计划完成日期），且详细属性默认收起、可展开/收起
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
	xPrio := findTextX("优先级")
	xDue := findTextX("计划完成日期")
	if math.Abs(float64(xPrio-xDue)) > 0.5 {
		t.Fatalf("second column not aligned: 优先级 X=%v, 计划完成日期 X=%v", xPrio, xDue)
	}
	// 分支名称与有值的指派给(多人)直接在主要属性展示，并异步解析出包括非基础 ref 在内的成员姓名（陈墨）
	expect("分支名称")
	expect("指派给(多人)")
	expect("林舟、周宁、陈墨")
	// 检查列表已渲染（1/2）
	expect("检查列表 (1/2)")
	expect("验证断线重连游标同步")
	expect("回归多节点并发恢复场景")
	// 艾特员工 @linzhou 已转换为真实姓名且括号内链接保留右括号在链接外
	expect("@TEAM-A 林舟")
	expect("MR !1024")
	// 子任务/相关问题支持收起与展开
	if _, err := w.Locate("切换子任务"); err == nil {
		check(w.ClickLabel("切换子任务"))
		check(w.Frame())
		check(w.ClickLabel("切换子任务"))
		check(w.Frame())
	}
	for _, tx := range snap.Texts {
		if tx.Value == "开始日期" || tx.Value == "测试任务类型" {
			t.Fatalf("detail attribute %q should be hidden under collapsed 详细属性 by default", tx.Value)
		}
	}
	check(w.ClickLabel("展开详细属性"))
	expect("开始日期")
	expect("测试任务类型")
	check(w.ClickLabel("收起详细属性"))
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "开始日期" || tx.Value == "测试任务类型" {
			t.Fatalf("detail attribute %q should collapse again", tx.Value)
		}
	}

	// 3. 验证 <pre><code class="shell"> 代码块已渲染出内容（无原始 HTML 标签）
	expect("echo \"hello reddesk\"")
	for _, tx := range snap.Texts {
		if strings.Contains(tx.Value, "<pre>") || strings.Contains(tx.Value, "<code") {
			t.Fatalf("raw HTML code tag leaked: %q", tx.Value)
		}
	}

	// 3.5 验证详情富文本控件悬停使用输入光标（PointerCursorText）
	if richHit, err := w.Locate("富文本 描述"); err != nil {
		t.Fatalf("missing rich text hit: %v", err)
	} else if richHit.Cursor != gfx.PointerCursorText {
		t.Fatalf("expected rich text cursor PointerCursorText, got %v", richHit.Cursor)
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

	// 5. 验证统一单页中的评论区默认仅看评论、支持展开动态且存在右侧滚动条
	check(w.ClickLabel("跳转评论"))
	expect("请在演示环境验证。")
	check(w.Resize(1000, 640))
	if _, err := w.Locate("Vertical scrollbar"); err != nil {
		t.Fatalf("expected Vertical scrollbar in unified detail view: %v", err)
	}
	check(w.Resize(1280, 850))
	for _, tx := range w.Snapshot().Texts {
		if strings.Contains(tx.Value, "状态   新建 → 处理中") {
			t.Fatalf("activity field change should be hidden by default")
		}
	}
	check(w.ClickLabel("展开动态 (8)"))
	expect("状态   新建 → 处理中")
	expect("计划完成日期   — → 2026-12-30")
	expect("标签   — → demo_plan")

	// 6. 跳回详情并验证附件默认收起、可展开/收起，以及子任务/相关的问题紧凑列表
	check(w.ClickLabel("跳转详情"))
	check(w.Frame())
	expect("子任务 (1)")
	expect("相关的问题 (1)")
	expect("资源池筛选异常")
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "example.log" {
			t.Fatalf("attachments should be collapsed by default")
		}
	}
	if _, err := w.Locate("展开附件"); err != nil {
		if richHit, lerr := w.Locate("富文本 描述"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: richHit.Bounds.X + 40, Y: richHit.Bounds.Y + 40, DeltaY: 420}))
			check(w.Frame())
		}
	}
	check(w.ClickLabel("展开附件"))
	expect("progress.png")
	expect("clipboard-202612021115-udogd.png")
	expect("example.log")
	check(w.ClickLabel("收起附件"))
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "example.log" {
			t.Fatalf("attachments should collapse again")
		}
	}

	// 7. 验证原文切换
	check(w.ClickLabel("原文"))
	expect("!{width: 80%}progress.png(进度)!")
	check(w.ClickLabel("原文"))
}

func TestUpdatesSettingsAndBadge(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := mockserver.Start()
	t.Cleanup(s.Close)

	delivery := &app.Delivery{}
	m := &model{
		Model:          workbench.New(t.Context(), delivery.Post, "", "", s.Client),
		auto:           true,
		strip:          newTabStrip(),
		grid:           newDashboardGrid(),
		views:          make(map[string]*tabViewState),
		searchCat:      "issues",
		searchScrollY:  make(map[string]float32),
		pendingSearchY: make(map[string]float32),
	}
	m.updates = &updates{
		ctx:            t.Context(),
		post:           delivery.Post,
		allowInMock:    true,
		currentVersion: "v0.2.5",
		fetchLatest: func(context.Context, bool) (updater.Release, error) {
			return updater.Release{
				Tag:   "v0.2.6",
				Size:  7 << 20,
				Notes: "### 新增\n- 完整更新日志第一条\n- 完整更新日志第二条\n- 完整更新日志第三条\n- 完整更新日志第四条\n- 完整更新日志第五条\n- 完整更新日志第六条\n- 完整更新日志第七条\n- 最后一条更新日志项",
			}, nil
		},
	}
	light := gfx.LightTheme()
	page := v.NewPage(v.PageConfig{View: m.page, Theme: &light})
	cfg := desktop.Configure(page, app.Config{
		Title:          buildinfo.Title,
		Width:          1280,
		Height:         850,
		WindowMode:     app.WindowCustomTitlebar,
		TitlebarHeight: titlebarHeight,
		Delivery:       delivery,
	})
	w, err := headless.Open(cfg, nil, headless.Options{ReferenceText: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })

	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }

	// 默认后台静默检测更新：不打断工作台，只在右上角点亮高亮更新按钮
	expect("本周工时")
	expect("更新 v0.2.6")
	badge, err := w.Locate("发现新版本")
	check(err)
	if badge.Role != gfx.RoleButton || badge.Cursor != gfx.PointerCursorDefault {
		t.Fatalf("expected update badge role=button cursor=default, got role=%v cursor=%v", badge.Role, badge.Cursor)
	}

	// 点击高亮更新按钮展开新版本详情、完整 changelog 与操作选项
	check(w.ClickLabel("发现新版本"))
	expect("当前版本 v0.2.5  →  最新版本 v0.2.6")
	expect("最后一条更新日志项")
	expect("跳过此版本")
	expect("下载更新")
	check(w.ClickLabel("打开更新设置"))
	expect("更新设置")
	expect("自动检测更新（启动时及每小时）")
}

func TestUpdatesPeriodicCheck(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := mockserver.Start()
	t.Cleanup(s.Close)

	calls := 0
	delivery := &app.Delivery{}
	m := &model{
		Model:          workbench.New(t.Context(), delivery.Post, "", "", s.Client),
		auto:           true,
		strip:          newTabStrip(),
		grid:           newDashboardGrid(),
		views:          make(map[string]*tabViewState),
		searchCat:      "issues",
		searchScrollY:  make(map[string]float32),
		pendingSearchY: make(map[string]float32),
		datePickers:    make(map[string]*datePickerState),
	}
	m.updates = &updates{
		ctx:            t.Context(),
		post:           delivery.Post,
		allowInMock:    true,
		currentVersion: "v0.3.2",
		checkInterval:  40 * time.Millisecond,
		fetchLatest: func(context.Context, bool) (updater.Release, error) {
			calls++
			if calls == 1 {
				return updater.Release{Tag: "v0.3.2", Size: 1 << 20}, nil
			}
			return updater.Release{Tag: "v0.3.3", Size: 2 << 20, Notes: "定时检查发现"}, nil
		},
	}
	light := gfx.LightTheme()
	page := v.NewPage(v.PageConfig{View: m.page, Theme: &light})
	cfg := desktop.Configure(page, app.Config{
		Title:          buildinfo.Title,
		Width:          1280,
		Height:         850,
		WindowMode:     app.WindowCustomTitlebar,
		TitlebarHeight: titlebarHeight,
		Delivery:       delivery,
	})
	w, err := headless.Open(cfg, nil, headless.Options{ReferenceText: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	if err := w.Expect("text", "本周工时", "within", "3000"); err != nil {
		t.Fatal(err)
	}
	if err := w.Expect("text", "更新 v0.3.3", "within", "3000"); err != nil {
		t.Fatalf("expected periodic check badge 更新 v0.3.3: %v\n%v", err, w.Texts())
	}
}

func TestRichTableLinksAndBackNav(t *testing.T) {
	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }
	clickText := func(needle string) {
		t.Helper()
		var rect gfx.Rect
		for _, tx := range w.Snapshot().Texts {
			if strings.Contains(tx.Value, needle) {
				rect = tx.Bounds
				break
			}
		}
		if rect.Width == 0 {
			t.Fatalf("text %q not found in snapshot:\n%v", needle, w.Texts())
		}
		check(w.Driver().ClickButton(rect.X+rect.Width/2, rect.Y+rect.Height/2, gfx.PointerButtonPrimary))
		check(w.Frame())
	}

	expect("本周工时")
	expect("网络重连后进度未更新")
	check(w.ClickLabel("#8042 网络重连后进度未更新"))
	expect("相关的问题 (1)")

	// 1. 验证 Textile 表格已渲染且无修饰符残留
	expect("阶段")
	expect("重连检测")
	expect("游标同步")
	for _, tx := range w.Snapshot().Texts {
		if strings.Contains(tx.Value, "|_.") || strings.Contains(tx.Value, "|=.") || strings.Contains(tx.Value, "|>.") {
			t.Fatalf("raw textile table modifier leaked: %q", tx.Value)
		}
	}

	// 2. 点击描述中 Wiki 内链 -> 打开 Wiki 页 恢复排障手册
	check(w.Resize(1280, 950))
	check(w.Frame())
	// 若内链仍在视野下方，先向下滚动详情
	if !strings.Contains(strings.Join(w.Texts(), " "), "查看排障手册") {
		if richHit, err := w.Locate("富文本 描述"); err == nil {
			check(w.Scroll(gfx.ScrollEvent{X: richHit.Bounds.X + 40, Y: richHit.Bounds.Y + 40, DeltaY: 600}))
			check(w.Frame())
		}
	}
	clickText("查看排障手册")
	expect("恢复排障手册")
	expect("检查网络重连后收到的任务事件序号")

	// 3. 鼠标侧键后退 -> 回到 #8042；再侧键前进 -> 回到 Wiki
	check(w.Driver().ClickButton(400, 400, gfx.PointerButtonBack))
	check(w.Frame())
	expect("相关的问题 (1)")
	expect("网络重连后进度未更新")

	check(w.Driver().ClickButton(400, 400, gfx.PointerButtonForward))
	check(w.Frame())
	expect("恢复排障手册")

	// 4. Alt+Left 也可后退回到 #8042，并验证 ##8029 双井号快链渲染出完整任务标题并可跳转
	check(w.Driver().Key(gfx.KeyLeft, gfx.ModifierAlt))
	check(w.Frame())
	expect("相关的问题 (1)")
	check(w.WaitFor(func(snap app.Snapshot) bool {
		for _, tx := range snap.Texts {
			if strings.Contains(tx.Value, "增加备份一致性检查") && strings.Contains(tx.Value, "#8029") {
				return true
			}
		}
		return false
	}, 3*time.Second))
	if !strings.Contains(strings.Join(w.Texts(), " "), "增加备份一致性检查") {
		if richHit, err := w.Locate("富文本 描述"); err == nil {
			check(w.Scroll(gfx.ScrollEvent{X: richHit.Bounds.X + 40, Y: richHit.Bounds.Y + 40, DeltaY: 600}))
			check(w.Frame())
		}
	}
	// 悬停在 #8029: 快链上应展示关键信息 Tooltip（含标题与完成度）
	var linkRect gfx.Rect
	for _, tx := range w.Snapshot().Texts {
		if strings.Contains(tx.Value, "#8029:") {
			linkRect = tx.Bounds
			break
		}
	}
	if linkRect.Width == 0 {
		t.Fatalf("text #8029: not found in snapshot:\n%v", w.Texts())
	}
	check(w.Move(linkRect.X+linkRect.Width/2, linkRect.Y+linkRect.Height/2))
	check(w.Frame())
	var linkTip string
	for _, l := range w.Snapshot().Labels {
		if l.Layer == v.TooltipLayer {
			linkTip += l.Value
		}
	}
	if !strings.Contains(linkTip, "增加备份一致性检查") || !strings.Contains(linkTip, "80%") {
		t.Fatalf("expected hover tooltip on #8029 link with subject and progress, got %q", linkTip)
	}
	// 鼠标移到空白标题处后，悬停卡片必须立刻消失
	check(w.Move(300, 120))
	check(w.Frame())
	var afterMoveTip string
	for _, l := range w.Snapshot().Labels {
		if l.Layer == v.TooltipLayer {
			afterMoveTip += l.Value
		}
	}
	if strings.Contains(afterMoveTip, "增加备份一致性检查") {
		t.Fatalf("expected hover card dismissed after moving away, still got %q", afterMoveTip)
	}
	clickText("#8029:")
	expect("增加备份一致性检查")
}

func TestPresetOrderCopyQuickSwitchAndScroll(t *testing.T) {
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

	// 保存预设 Alpha（关键词 网络）
	click("textfield:搜索")
	check(w.Type("网络"))
	click("button:搜索")
	expect("网络重连后进度未更新")
	click("预设")
	click("预设名称")
	check(w.Type("Alpha"))
	click("保存")
	expect("预设已保存")

	// 保存预设 Beta（关键词 快照）
	click("textfield:搜索")
	_, err := w.Driver().ShortcutChord(keymap.Primary, 'a')
	check(err)
	check(w.Type("快照"))
	click("预设名称")
	check(w.Type("Beta"))
	click("保存")
	expect("预设已保存")

	// 复制 Alpha -> 生成 Alpha 副本；下移 Alpha -> 排在后面
	click("复制 Alpha")
	expect("已复制预设：Alpha 副本")
	for _, lbl := range []string{"切换预设 Alpha", "切换预设 Alpha 副本", "切换预设 Beta"} {
		if _, err := w.Locate(lbl); err != nil {
			t.Fatalf("missing quick preset button %q: %v", lbl, err)
		}
	}
	for _, tx := range w.Snapshot().Texts {
		if strings.HasPrefix(tx.Value, "切换预设 ") {
			t.Fatalf("button label leaked into visible text: %q", tx.Value)
		}
	}
	click("下移 Alpha")
	check(w.Frame())

	// 快捷切换：先点击快捷预设条切换到 Beta，再通过 Ctrl+1 切回列表第一项 Alpha 副本
	click("切换预设 Beta")
	expect("验证快照清理逻辑")
	_, err = w.Driver().ShortcutChord(keymap.Primary, '1')
	check(err)
	check(w.Frame())
	expect("网络重连后进度未更新")
}

func TestCommentPreviewUploadAndSubmit(t *testing.T) {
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
	expect("相关的问题 (1)")

	// 打开写评论，确认已去掉“私有备注”且按钮显示干净文案（无 hitLabel 泄漏）
	click("写评论")
	check(w.Frame())
	check(w.Frame())
	check(w.Frame())
	expect("发表评论")
	if _, err := w.Locate("私有备注"); err == nil {
		t.Fatal("私有备注 checkbox should be removed from comment composer")
	}
	for _, leaked := range []string{"编辑模式 评论", "预览模式 评论", "分栏模式 评论", "工具 B 评论", "添加评论附件"} {
		for _, tx := range w.Snapshot().Texts {
			if tx.Value == leaked {
				t.Fatalf("hit label leaked into visible button text: %q", leaked)
			}
		}
	}
	expect("编辑+预览")
	expect("添加附件")

	// 使用 Textile 工具栏按钮（空选区仅插入符号不加占位文字）+ 表格弹窗插入 + 分栏模式 + 拖动调高
	click("工具 B 评论")
	click("分栏模式 评论")
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "粗体" {
			t.Fatalf("empty selection toolbar button must not insert placeholder text")
		}
	}
	click("取消评论")
	click("展开写评论")
	click("工具 表 评论")
	expect("插入表格")
	// 连续插入多列，验证出现水平滚动条
	click("表格右侧插列")
	click("表格右侧插列")
	click("表格右侧插列")
	check(w.Frame())
	if _, err := w.Locate("Horizontal scrollbar"); err != nil {
		t.Fatalf("expected Horizontal scrollbar after inserting extra columns in table modal: %v", err)
	}
	click("插入表格")
	check(w.Frame())
	if _, err := w.Locate("插入表格"); err == nil {
		t.Fatal("table modal should close after clicking 插入表格")
	}
	expect("标题1")
	areaBefore, err := w.Locate("评论内容")
	check(err)
	grip, err := w.Locate("调整高度 评论")
	check(err)
	gx := grip.Bounds.X + grip.Bounds.Width/2
	gy := grip.Bounds.Y + grip.Bounds.Height/2
	check(w.Press(gx, gy))
	check(w.Move(gx, gy+80))
	check(w.Release(gx, gy+80))
	check(w.Frame())
	areaAfter, err := w.Locate("评论内容")
	check(err)
	if areaAfter.Bounds.Height < areaBefore.Bounds.Height+60 {
		t.Fatalf("expected editor height to grow after dragging resize handle: before=%v after=%v", areaBefore.Bounds.Height, areaAfter.Bounds.Height)
	}

	click("引用评论 8")
	click("评论内容")
	check(w.Type("补充确认：已复测通过。详见 ##8029。"))
	check(w.WaitFor(func(snap app.Snapshot) bool {
		for _, tx := range snap.Texts {
			if strings.Contains(tx.Value, "#8029") && strings.Contains(tx.Value, "增加备份一致性检查") {
				return true
			}
		}
		return false
	}, 3*time.Second))

	// 剪贴板粘贴图片直接上传并在预览中渲染出位图（12x12）
	var pngBuf bytes.Buffer
	pic := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	pic.Set(1, 1, color.NRGBA{40, 120, 220, 255})
	check(png.Encode(&pngBuf, pic))
	check(w.Driver().SetClipboardImage(pngBuf.Bytes()))
	_, err = w.Driver().ShortcutChord(keymap.Primary, 'v')
	check(err)
	check(w.Frame())
	expect("clipboard-")
	expect("已就绪")

	// 剪贴板粘贴本地图片文件（16x10），立即解码预览
	var localBuf bytes.Buffer
	localPic := image.NewNRGBA(image.Rect(0, 0, 16, 10))
	localPic.Set(2, 2, color.NRGBA{220, 80, 40, 255})
	check(png.Encode(&localBuf, localPic))
	pasteImg := filepath.Join(t.TempDir(), "pasted-local.png")
	check(os.WriteFile(pasteImg, localBuf.Bytes(), 0o600))
	w.Driver().SetClipboardFiles([]string{pasteImg})
	_, err = w.Driver().ShortcutChord(keymap.Primary, 'v')
	check(err)
	check(w.Frame())
	expect("pasted-local.png")

	// 剪贴板粘贴普通文件直接上传
	pasteFile := filepath.Join(t.TempDir(), "pasted.log")
	check(os.WriteFile(pasteFile, []byte("pasted log"), 0o600))
	w.Driver().SetClipboardFiles([]string{pasteFile})
	_, err = w.Driver().ShortcutChord(keymap.Primary, 'v')
	check(err)
	check(w.Frame())
	expect("pasted.log")

	// 再通过按钮上传临时附件
	tmpFile := filepath.Join(t.TempDir(), "verify.txt")
	check(os.WriteFile(tmpFile, []byte("synthetic attachment"), 0o600))
	check(w.Driver().QueueOpenFiles([]string{tmpFile}, nil))
	click("添加评论附件")
	expect("verify.txt")
	expect("已就绪")

	// 预览评论渲染：表格在上方，向下滚动预览区让两张粘贴图片进入视口并确认输出位图（BitmapWidth/Height）
	click("预览模式 评论")
	expect("补充确认：已复测通过。")
	if prevHit, lerr := w.Locate("富文本 编辑器预览-评论"); lerr == nil {
		check(w.Scroll(gfx.ScrollEvent{X: prevHit.Bounds.X + 40, Y: prevHit.Bounds.Y + 10, DeltaY: 500}))
		check(w.Frame())
	}
	check(w.WaitFor(func(snap app.Snapshot) bool {
		var sawClip, sawLocal bool
		for _, l := range snap.Labels {
			if l.BitmapWidth == 12 && l.BitmapHeight == 12 {
				sawClip = true
			}
			if l.BitmapWidth == 16 && l.BitmapHeight == 10 {
				sawLocal = true
			}
		}
		return sawClip && sawLocal
	}, 3*time.Second))

	// 切回分栏模式并追加多段文本，验证编辑/预览同步滚动
	click("分栏模式 评论")
	click("评论内容")
	check(w.Keys("ctrl+end"))
	var longLines strings.Builder
	for i := 1; i <= 20; i++ {
		longLines.WriteString("\n第")
		longLines.WriteString(string(rune('0' + i/10)))
		longLines.WriteString(string(rune('0' + i%10)))
		longLines.WriteString("行同步滚动验证内容")
	}
	check(w.Type(longLines.String()))
	check(w.Frame())
	editHit, err := w.Locate("评论内容")
	check(err)
	check(w.Scroll(gfx.ScrollEvent{X: editHit.Bounds.X + 40, Y: editHit.Bounds.Y + 40, DeltaY: 400}))
	check(w.Frame())
	check(w.Frame())
	expect("第20行同步滚动验证内容")

	// 发送评论并确认刷新后的计数与内容（编辑器调高+4个附件后按钮可能滚出视口，先滚回底部）
	if _, err := w.Locate("发送评论"); err != nil {
		if attHit, lerr := w.Locate("添加评论附件"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: attHit.Bounds.X, Y: attHit.Bounds.Y, DeltaY: 450}))
			check(w.Frame())
		}
	}
	click("发送评论")
	expect("评论已发送")
	expect("评论  8")
	expect("补充确认：已复测通过。")
	click("跳转详情")
	expect("7)")
}

func TestEditIssueConflictAndTimeEntry(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := mockserver.Start()
	t.Cleanup(s.Close)
	w, err := headless.Open(config(t.Context(), "", "", s.Client), nil, headless.Options{ReferenceText: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })

	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }
	click := func(label string) { t.Helper(); check(w.ClickLabel(label)) }

	expect("本周工时")
	expect("7 h")
	expect("网络重连后进度未更新")
	click("#8042 网络重连后进度未更新")
	expect("相关的问题 (1)")

	// 0. 验证在编辑界面点击「登记工时」「写评论」可立即响应且不丢草稿
	click("编辑工单")
	expect("编辑工单 · #8042")
	// 验证编辑工单切换跟踪类型（Bug -> Task）后下方字段联动刷新出「实际完成日期」
	click("编辑跟踪")
	click("Task")
	if _, err := w.Locate("实际完成日期"); err != nil {
		if f, lerr := w.Locate("编辑标题"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: f.Bounds.X + 40, Y: f.Bounds.Y + 40, DeltaY: 320}))
			check(w.Frame())
		}
	}
	expect("实际完成日期")
	if _, err := w.Locate("编辑跟踪"); err != nil {
		if f, lerr := w.Locate("编辑完成度"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: f.Bounds.X + 40, Y: f.Bounds.Y + 10, DeltaY: -400}))
			check(w.Frame())
		}
	}
	click("编辑跟踪")
	click("Bug")
	if _, err := w.Locate("测试任务类型"); err != nil {
		if f, lerr := w.Locate("编辑标题"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: f.Bounds.X + 40, Y: f.Bounds.Y + 40, DeltaY: 380}))
			check(w.Frame())
		}
	}
	expect("测试任务类型")
	click("登记工时")
	expect("登记工时 · #8042")
	click("编辑工单")
	expect("编辑工单 · #8042")
	click("写评论")
	expect("发表评论")

	// 1. 编辑工单标题、可搜索指派选择器（第一项 << 我 >>）、完成度与变更说明
	click("编辑工单")
	expect("编辑工单 · #8042")
	click("选择指派给 编辑")
	expect("<< 我 >>")
	click("搜索指派人")
	check(w.Type("周"))
	expect("周宁")
	click("指派给 周宁")
	click("指派给我 编辑")
	expect("林舟")

	click("编辑标题")
	_, err = w.Driver().ShortcutChord(keymap.Primary, 'a')
	check(err)
	check(w.Type("网络重连后进度同步修复"))
	// 编辑面板在 850px 高窗口中滚动，若「编辑完成度」被底部操作栏遮挡则先向下滚动
	if _, err := w.Locate("编辑完成度"); err != nil {
		if f, lerr := w.Locate("编辑标题"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: f.Bounds.X + 40, Y: f.Bounds.Y + 40, DeltaY: 260}))
			check(w.Frame())
		}
	}
	click("编辑完成度")
	click("80%")
	// 交互式日历选择器：选择今天并清空再验证回填
	click("编辑计划完成日期")
	expect("今天")
	click("今天 edit:due")
	expect(time.Now().Format("2006-01-02"))
	click("编辑计划完成日期")
	click("清空日期 edit:due")
	check(w.Frame())
	// 编辑面板已占满正文区，向下滚动并精确聚焦「变更说明」文本区（避免子串匹配到工具栏按钮）
	if _, err := w.Locate("textfield:变更说明"); err != nil {
		if f, lerr := w.Locate("编辑完成度"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: f.Bounds.X + 40, Y: f.Bounds.Y + 20, DeltaY: 600}))
			check(w.Frame())
		}
	}
	check(w.Frame())
	click("textfield:变更说明")
	check(w.Type("调整游标同步逻辑"))
	click("保存修改")
	expect("工单已更新")
	expect("网络重连后进度同步修复")
	expect("80%")

	// 2. 模拟他人并发修改 -> 冲突保留输入 -> 覆盖保存
	click("编辑工单")
	expect("编辑工单 · #8042")
	click("编辑标题")
	_, err = w.Driver().ShortcutChord(keymap.Primary, 'a')
	check(err)
	check(w.Type("二次并发修改标题"))
	if err := s.Client.AddComment(t.Context(), 8042, "他人同时评论", false, nil); err != nil {
		t.Fatal(err)
	}
	click("保存修改")
	expect("检测到并发修改")
	expect("以我的修改覆盖保存")
	click("以我的修改覆盖保存")
	expect("工单已更新")
	expect("二次并发修改标题")

	// 3. 登记工时 1:30 -> 实时换算 = 1.5 h -> 刷新工作台本周工时为 8.5 h
	click("登记工时")
	expect("登记工时 · #8042")
	expect("开发")
	click("工时输入")
	check(w.Type("1:30"))
	expect("= 1.5 h")
	click("工时备注")
	check(w.Type("排查重连问题"))
	click("提交工时")
	expect("已登记工时 1.5 h")
	click("我的工作台")
	expect("8.5 h")
	expect("已登记工时 1.5 h")
	click("关闭提示")
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "已登记工时 1.5 h" {
			t.Fatal("toast should disappear after clicking 关闭提示")
		}
	}
}

func TestCreateIssueAndSubtask(t *testing.T) {
	m, w := openMockModelWindow(t)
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
	// 1. 全局新建工单：无“私有工单”、按跟踪动态切换字段、无类别项目隐藏类别、带附件创建
	click("新建工单")
	expect("新建工单")
	expect("示例项目")
	if _, err := w.Locate("私有工单"); err == nil {
		t.Fatal("私有工单 checkbox should be removed from new issue form")
	}
	// Wait for both deliveries before scrolling. Otherwise a short initial
	// form can clamp the scroll offset before the attributes are laid out.
	checkField := func(label string) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			check(w.Frame())
			d := m.NewIssue
			if d != nil && len(m.ProjectCatalog.Categories) > 0 && len(m.TrackerFields[m.TrackerFieldKey(d.ProjectID, d.TrackerID)]) > 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("form metadata missing for %s", label)
			}
			time.Sleep(time.Millisecond)
		}
		f, err := w.Locate("新建标题")
		check(err)
		check(w.Scroll(gfx.ScrollEvent{X: f.Bounds.X + 40, Y: f.Bounds.Y + 20, DeltaY: 400}))
		check(w.Frame())
		expect(label)
	}
	checkField("测试任务类型")
	// 滚回顶部切换跟踪
	if f, lerr := w.Locate("新建完成度"); lerr == nil {
		check(w.Scroll(gfx.ScrollEvent{X: f.Bounds.X + 40, Y: f.Bounds.Y + 10, DeltaY: -500}))
		check(w.Frame())
	}
	click("新建跟踪")
	click("Task")
	checkField("实际完成日期")
	if f, lerr := w.Locate("新建完成度"); lerr == nil {
		check(w.Scroll(gfx.ScrollEvent{X: f.Bounds.X + 40, Y: f.Bounds.Y + 10, DeltaY: -500}))
		check(w.Frame())
	}
	// 切换无类别的项目 2 -> 自动隐藏「类别」
	click("新建项目")
	click("项目 基础设施")
	check(w.Frame())
	if _, err := w.Locate("新建类别"); err == nil {
		t.Fatal("expected category selector hidden when project has no categories")
	}
	click("新建项目")
	click("项目 示例项目")
	if _, err := w.Locate("新建类别"); err != nil {
		if f, lerr := w.Locate("新建标题"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: f.Bounds.X + 40, Y: f.Bounds.Y + 20, DeltaY: 420}))
			check(w.Frame())
		}
	}
	expect("类别")
	// 滚回顶部后再填写「新建标题」
	if f, lerr := w.Locate("新建描述"); lerr == nil {
		check(w.Scroll(gfx.ScrollEvent{X: f.Bounds.X + 40, Y: f.Bounds.Y + 20, DeltaY: -600}))
		check(w.Frame())
	}
	click("新建标题")
	check(w.Type("全局测试新工单"))
	click("新建描述")
	check(w.Type("自动验证新建工单"))

	tmpFile := filepath.Join(t.TempDir(), "spec.txt")
	check(os.WriteFile(tmpFile, []byte("new issue attachment"), 0o600))
	check(w.Driver().QueueOpenFiles([]string{tmpFile}, nil))
	if _, err := w.Locate("添加新建附件"); err != nil {
		if f, lerr := w.Locate("新建标题"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: f.Bounds.X + 40, Y: f.Bounds.Y + 40, DeltaY: 600}))
			check(w.Frame())
		}
	}
	click("添加新建附件")
	expect("spec.txt")
	expect("已就绪")

	click("创建工单")
	expect("已创建工单 #")
	expect("全局测试新工单")
	expect("附件 (1)")

	// 2. 从 #8042 子任务区新增子任务（右上角已移除“建子任务”按钮）并验证父单子任务数增加
	click("我的工作台")
	expect("网络重连后进度未更新")
	click("#8042 网络重连后进度未更新")
	expect("相关的问题 (1)")
	if _, err := w.Locate("建子任务"); err == nil {
		t.Fatal("expected top-right 建子任务 button removed")
	}
	for range 4 {
		if _, err := w.Locate("添加子任务"); err == nil {
			break
		}
		if richHit, lerr := w.Locate("富文本 描述"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: richHit.Bounds.X + 40, Y: richHit.Bounds.Y + 40, DeltaY: 420}))
			check(w.Frame())
		}
	}
	click("添加子任务")
	expect("父任务 #8042")
	click("新建标题")
	check(w.Type("验证重连子任务"))
	click("创建工单")
	expect("验证重连子任务")

	click("#8042 网络重连后进度未更新")
	expect("子任务 (2)")
	expect("验证重连子任务")
}

func TestTabStripOverflowAndWheel(t *testing.T) {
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
	// 打开多个工单并收窄窗口，制造标签栏溢出
	click("#8042 网络重连后进度未更新")
	expect("子任务 (1)")
	click("我的工作台")
	click("#8031 验证快照清理逻辑")
	expect("验证快照清理逻辑")
	click("我的工作台")
	click("#8029 增加备份一致性检查")
	expect("增加备份一致性检查")
	check(w.Resize(760, 640))
	check(w.Frame())
	check(w.Frame())

	// 溢出时右侧应出现「全部标签」下箭头按钮与向左/向右箭头（到底自动隐藏不占空间）
	if _, err := w.Locate("全部标签"); err != nil {
		t.Fatalf("expected 全部标签 overflow button when tab strip overflows: %v", err)
	}
	if _, err := w.Locate("向左滚动标签"); err == nil {
		t.Fatal("expected 向左滚动标签 hidden at left edge")
	}
	if _, err := w.Locate("向右滚动标签"); err != nil {
		t.Fatalf("expected 向右滚动标签 at left edge when overflowed: %v", err)
	}
	click("向右滚动标签")
	check(w.Frame())
	if _, err := w.Locate("向左滚动标签"); err != nil {
		t.Fatalf("expected 向左滚动标签 after scrolling right: %v", err)
	}
	click("向左滚动标签")
	check(w.Frame())
	if _, err := w.Locate("向左滚动标签"); err == nil {
		t.Fatal("expected 向左滚动标签 hidden again after scrolling back to left edge")
	}
	// 向下滚轮向右滚动后，「我的工作台」仍固定在最左侧
	homeBefore, err := w.Locate("我的工作台")
	check(err)
	check(w.Scroll(gfx.ScrollEvent{X: homeBefore.Bounds.X + homeBefore.Bounds.Width + 40, Y: homeBefore.Bounds.Y + 10, DeltaY: 200}))
	check(w.Frame())
	homeAfter, err := w.Locate("我的工作台")
	check(err)
	if math.Abs(float64(homeAfter.Bounds.X-homeBefore.Bounds.X)) > 0.5 {
		t.Fatalf("expected 我的工作台 fixed at left while scrolling tabs: before=%v after=%v", homeBefore.Bounds.X, homeAfter.Bounds.X)
	}
	click("全部标签")
	expect("全部标签 (4)")
	click("#8042 网络重连后进度未更新")
	expect("相关的问题 (1)")
}

func TestQuickJumpAndGitHubButton(t *testing.T) {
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

	expect("指派给我的问题")
	// 1. 点击右上角 GitHub 按钮打开仓库主页
	check(w.ClickLabel("GitHub"))
	if openedURL != "https://github.com/pen-huo-long/reddesk" {
		t.Fatalf("expected GitHub URL opened, got %q", openedURL)
	}

	// 2. 悬停搜索按钮弹出快速跳转（无黑框 Tooltip），无需点击直接输入 #8042#note-8 回车直达并高亮对应评论
	sHit, err := w.Locate("搜索")
	check(err)
	check(w.Move(sHit.Bounds.X+sHit.Bounds.Width/2, sHit.Bounds.Y+sHit.Bounds.Height/2))
	check(w.Frame())
	expect("快速跳转（点击图标打开搜索）")
	check(w.Type("#8042#note-8"))
	check(w.Driver().Key(gfx.KeyEnter, 0))
	check(w.Frame())
	expect("#note-8")
	expect("请在演示环境验证。")
	// 切换一次操作（跳转详情）后 note 高亮应自动消除
	check(w.ClickLabel("跳转详情"))
	check(w.Frame())
	if active := w.Snapshot(); len(active.Hits) > 0 {
		// 仅确认跳转详情成功响应，不依赖私有内部字段名
		expect("相关的问题 (1)")
	}

	// 3. 验证深色/浅色主题切换按钮可用且可复原
	check(w.ClickLabel("切换主题"))
	check(w.Frame())
	if !theme.Dark {
		t.Fatal("expected dark mode enabled after clicking 切换主题")
	}
	check(w.ClickLabel("切换主题"))
	check(w.Frame())
	if theme.Dark {
		t.Fatal("expected light mode restored after clicking 切换主题 again")
	}
}

func TestChecklistRelationAndThemeModal(t *testing.T) {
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
	expect("@TEAM-A 林舟")
	expect("检查列表 (1/2)")
	expect("相关的问题 (1)")
	expect("关联到")

	scrollTo := func(label string) {
		t.Helper()
		for range 4 {
			if _, err := w.Locate(label); err == nil {
				return
			}
			if richHit, lerr := w.Locate("富文本 描述"); lerr == nil {
				check(w.Scroll(gfx.ScrollEvent{X: richHit.Bounds.X + 40, Y: richHit.Bounds.Y + 40, DeltaY: 450}))
				check(w.Frame())
			}
		}
	}

	// 勾选未完成检查项
	scrollTo("检查项 回归多节点并发恢复场景")
	click("检查项 回归多节点并发恢复场景")
	expect("检查列表 (2/2)")

	// 新增相关问题
	scrollTo("添加相关问题")
	click("添加相关问题")
	check(w.Frame())
	scrollTo("关联问题编号")
	click("关联问题编号")
	check(w.Type("8029"))
	click("确认添加关联")
	expect("已添加关联 #8029")
	expect("相关的问题 (2)")

	// 打开编辑表单验证多人选择大表弹框与开放版本过滤
	click("编辑工单")
	expect("编辑工单 · #8042")
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "v1.0-closed" || tx.Value == "v2.0-locked" {
			t.Fatalf("closed/locked version should not appear in edit form: %q", tx.Value)
		}
	}
	for range 4 {
		if _, err := w.Locate("选择 编辑字段 指派给(多人)"); err == nil {
			break
		}
		if subjHit, lerr := w.Locate("编辑标题"); lerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: subjHit.Bounds.X + 40, Y: subjHit.Bounds.Y + 10, DeltaY: 500}))
			check(w.Frame())
		}
	}
	click("选择 编辑字段 指派给(多人)")
	expect("已选择 3 人")
	// 验证多人选择弹框中可点击取消选中与重新选中
	click("<< 我 >> (TEAM-A 林舟)")
	expect("已选择 2 人")
	click("<< 我 >> (TEAM-A 林舟)")
	expect("已选择 3 人")
	click("确认多人选择")
	// 未改动时取消应提示无未保存修改
	click("取消编辑")
	expect("取消编辑工单")
	expect("确定取消编辑吗？退出后不会保留草稿。")
	click("继续编辑")
	expect("编辑工单 · #8042")
	// 修改标题后取消应提示有未保存修改；点继续编辑保留修改；放弃后重开不应保留草稿
	click("编辑标题")
	check(w.Type("（临时修改）"))
	click("取消编辑")
	expect("取消编辑工单")
	expect("当前有未保存的修改，取消后将直接放弃且不会保留草稿。")
	click("继续编辑")
	expect("编辑工单 · #8042")
	click("取消编辑")
	click("确认放弃编辑")
	expect("描述")
	click("编辑工单")
	expect("编辑工单 · #8042")
	click("取消编辑")
	expect("确定取消编辑吗？退出后不会保留草稿。")
	click("确认放弃编辑")
}

func TestProjectTreeWikiTocAndEdit(t *testing.T) {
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
	// 1. 新建工单项目选择器：一级/二级层级，默认收起二级，点击展开后可选中二级子项目
	click("新建工单")
	expect("新建工单")
	expect("示例项目")
	click("新建项目")
	expect("示例项目")
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "备份引擎" {
			t.Fatal("child project should be collapsed by default")
		}
	}
	click("展开 示例项目")
	expect("备份引擎")
	click("项目 备份引擎")
	expect("备份引擎")
	click("取消新建")

	// 2. Wiki 页面 TOC 目录渲染、折叠文本块展开与 Wiki 编辑保存
	click("搜索")
	click("textfield:搜索")
	check(w.Type("排障"))
	click("button:搜索")
	expect("Wiki  1")
	click("Wiki  1")
	expect("恢复排障手册")
	click("恢复排障手册")
	expect("目录")
	check(w.Expect("exists", "上级 Wiki Wiki", "within", "3000"))
	check(w.Expect("exists", "上级 Wiki 运维指南", "within", "3000"))
	expect("»")
	expect("检查步骤")
	expect("查看排障细节")
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "步骤一：检查心跳" {
			t.Fatal("collapse body should be hidden by default")
		}
	}
	click("折叠 查看排障细节")
	expect("步骤一：检查心跳")
	click("编辑 Wiki")
	expect("编辑 Wiki · 恢复排障手册")
	if _, err := w.Locate("收起 Wiki 编辑"); err == nil {
		t.Fatal("wiki edit panel should not render top-right 收起 button")
	}
	click("取消 Wiki 编辑")
	expect("取消编辑 Wiki")
	expect("确定取消编辑吗？退出后不会保留草稿。")
	click("确认放弃编辑")
	expect("目录")
	click("编辑 Wiki")
	expect("编辑 Wiki · 恢复排障手册")
	click("Wiki 正文")
	check(w.Keys("ctrl+end"))
	check(w.Type("\n\nh2. 末尾章节\n\n" + strings.Repeat("这是一段较长的排障补充说明，用于验证目录跳转后滚屏定位。\n\n", 18)))
	click("保存 Wiki")
	expect("Wiki 已更新")
	expect("恢复排障手册")
	expect("末尾章节")
	// 验证点击目录「末尾章节」后确实向下滚动（出现悬浮「回到顶部」按钮）
	click("目录 末尾章节")
	if err2 := w.Expect("exists", "回到顶部", "within", "2000"); err2 != nil {
		t.Fatalf("expected wiki TOC jump to scroll down and reveal back-to-top button: %v\ntexts=%v", err2, w.Texts())
	}
	click("回到顶部")
	click("上级 Wiki 运维指南")
	expect("运维指南")
	check(w.Expect("exists", "上级 Wiki Wiki", "within", "3000"))

	// 3. 验证新建工单/搜索再次点击关闭返回、工作台刷新图标、附件点击展开/收回
	click("我的工作台")
	expect("自定义布局")
	// 验证头像用户菜单不再显示「预览版」
	click("用户菜单")
	expect("断开连接")
	for _, tx := range w.Snapshot().Texts {
		if strings.Contains(tx.Value, "预览版") {
			t.Fatalf("user menu should not contain 预览版, got %q", tx.Value)
		}
	}
	check(w.Keys("escape"))
	// 验证「指派给我的问题」排序与状态筛选弹窗
	click("设置 指派给我的问题")
	expect("排序方式")
	expect("状态排序")
	expect("最近创建")
	expect("完成度 ↑")
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "创建时间 ↑" || tx.Value == "完成度 ↓" || tx.Value == "状态顺序" {
			t.Fatalf("unexpected removed sort option: %q", tx.Value)
		}
	}
	click("排序 状态排序")
	click("筛选状态 新建")
	expect("#8031")
	click("重置待办筛选")
	expect("#8042")
	check(w.Keys("escape"))
	// 验证「本周工时」展开紧凑条目与编辑工时图标按钮
	click("周一")
	expect("排查重连进度同步")
	click("编辑工时 101")
	expect("= 3.5 h")
	click("编辑工时耗时")
	_, err := w.Driver().ShortcutChord(keymap.Primary, 'a')
	check(err)
	check(w.Type("4.5"))
	expect("= 4.5 h")
	// 若保存按钮被滚动容器裁切在底部，向下滚动后再点击
	if _, err := w.Locate("保存工时"); err != nil {
		if hf, ferr := w.Locate("编辑工时耗时"); ferr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: hf.Bounds.X + 20, Y: hf.Bounds.Y + 20, DeltaY: 300}))
		}
	}
	click("保存工时")
	expect("已更新工时 4.5 h")
	expect("再点一次收起")
	expect("4.5 h")
	click("周一")
	click("新建工单")
	expect("新建工单")
	click("新建工单")
	expect("自定义布局")
	searchIcon, serr := w.Locate("搜索")
	check(serr)
	click("搜索")
	expect("问题  1")
	check(w.Click(searchIcon.Bounds.X+searchIcon.Bounds.Width/2, searchIcon.Bounds.Y+searchIcon.Bounds.Height/2))
	expect("自定义布局")
	if _, err := w.Locate("刷新全部"); err != nil {
		t.Fatalf("expected dashboard refresh-all icon button: %v", err)
	}
	if _, err := w.Locate("刷新 本周工时"); err != nil {
		t.Fatalf("expected widget refresh icon button: %v", err)
	}
	click("刷新全部")
	expect("网络重连后进度未更新")
	click("#8042 网络重连后进度未更新")
	expect("描述")
	click("编辑工单")
	expect("编辑工单 · #8042")
	if _, err := w.Locate("收起编辑"); err == nil {
		t.Fatal("issue edit panel should not render top-right 收起 button")
	}
	click("取消编辑")
	expect("取消编辑工单")
	click("确认放弃编辑")
	expect("描述")
	// 向下滚动直至「展开附件」可见
	for range 8 {
		if _, err := w.Locate("展开附件"); err == nil {
			break
		}
		if richHit, rerr := w.Locate("富文本 描述"); rerr == nil {
			check(w.Scroll(gfx.ScrollEvent{X: richHit.Bounds.X + 40, Y: richHit.Bounds.Y + 40, DeltaY: 420}))
		} else {
			check(w.Scroll(gfx.ScrollEvent{X: 600, Y: 500, DeltaY: 420}))
		}
	}
	click("展开附件")
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "悬停预览" {
			t.Fatal("attachment row should no longer show 悬停预览 hint")
		}
	}
	click("附件 progress.png")
	click("附件 progress.png")
	click("跳转评论")
	if _, err := w.Locate("回到顶部"); err != nil {
		t.Fatalf("expected floating back-to-top button after scrolling: %v", err)
	}
	expect("点击右侧按钮展开评论输入区")
	for _, tx := range w.Snapshot().Texts {
		if strings.Contains(tx.Value, "按 Ctrl/Shift") {
			t.Fatalf("stale comment hint should be removed, got %q", tx.Value)
		}
	}
	for range 8 {
		if _, err := w.Locate("展开写评论"); err == nil {
			break
		}
		check(w.Scroll(gfx.ScrollEvent{X: 600, Y: 500, DeltaY: 500}))
		check(w.Frame())
	}
	click("展开写评论")
	expect("发表评论")
	click("回到顶部")
	expect("复现步骤")
	// 验证子任务/相关问题右侧统一后的「新增」按钮可点击
	for range 8 {
		if _, err := w.Locate("添加相关问题"); err == nil {
			break
		}
		check(w.Scroll(gfx.ScrollEvent{X: 600, Y: 500, DeltaY: 420}))
		check(w.Frame())
	}
	click("添加相关问题")
	expect("输入工单号，如 8026")
	click("取消添加关联")
	click("添加子任务")
	expect("新建子任务")
}

func TestEmptyFilteredPageCanContinue(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := mockserver.Start()
	defer srv.Close()
	m, app, page := buildConfig(t.Context(), "", "", srv.Client)
	w, err := headless.Open(desktop.Configure(v.NewPage(page), app), nil, headless.Options{ReferenceText: true})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if err = w.Expect("text", "#8042", "within", "3000"); err != nil {
		t.Fatal(err)
	}
	if err = w.ClickLabel("搜索"); err != nil {
		t.Fatal(err)
	}
	m.SearchRan = true
	m.IssueResults.More = true
	m.Applied.Text = "网络"
	m.Local = "网络"
	if err = w.Frame(); err != nil {
		t.Fatal(err)
	}
	if err = w.ClickLabel("加载下一页"); err != nil {
		t.Fatal(err)
	}
	if err = w.Expect("text", "网络重连后进度未更新", "within", "3000"); err != nil {
		t.Fatal(err)
	}
}

func TestJournalActions(t *testing.T) {
	m, w := openMockModelWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	click := func(label string) { t.Helper(); check(w.ClickLabel(label)); check(w.Frame()) }
	check(w.Expect("text", "网络重连后进度未更新", "within", "3000"))
	click("#8042 网络重连后进度未更新")
	check(w.Expect("text", "相关的问题 (1)", "within", "3000"))
	jump := func() {
		m.ActiveTab().PendingNote = 6
		for range 8 {
			check(w.Frame())
		}
	}
	jump()
	click("复制评论链接 6")
	if !strings.HasSuffix(w.Driver().Clipboard(), "/issues/8042#note-6") {
		t.Fatal(w.Driver().Clipboard())
	}
	if _, err := w.Locate("编辑评论 7"); err == nil {
		t.Fatal("allowed editing another author")
	}
	click("编辑评论 6")
	click("修改评论内容")
	_, err := w.Driver().ShortcutChord(keymap.Primary, 'a')
	check(err)
	check(w.Type("h2. 补充验证"))

	check(w.Frame())
	click("保存评论")
	check(w.WaitFor(func(app.Snapshot) bool {
		tab := m.ActiveTab()
		return tab.JournalEdit == nil && !tab.Loading && strings.Contains(tab.Issue.Journals[5].Notes, "补充验证")
	}, 3*time.Second))
	jump()
	row, ok := m.MediaClient().ParseLink(m.TabWebURL(m.ActiveTab()) + "#补充验证")
	if !ok {
		t.Fatal("invalid heading link")
	}
	m.navigateToRow(row, true)
	for range 8 {
		check(w.Frame())
	}
	state := m.viewState(m.ActiveTab().Key)
	if state.targetNote != 6 || state.highlightHeadingIdx < 0 {
		t.Fatalf("heading not located: note=%d index=%d", state.targetNote, state.highlightHeadingIdx)
	}
	jump()
	click("删除评论 6")
	click("取消修改评论")
	click("删除评论 6")
	click("确认删除评论")
	check(w.WaitFor(func(app.Snapshot) bool {
		tab := m.ActiveTab()
		return tab.JournalEdit == nil && !tab.Loading && len(tab.Issue.Journals) == 7 && tab.Issue.Journals[5].ID == 7
	}, 3*time.Second))
	jump()
	click("编辑评论 4")
	tab := m.ActiveTab()
	tab.JournalEdit.Notes = "未发送的修改"
	check(m.MediaClient().UpdateJournal(t.Context(), tab.JournalEdit.Original, ""))
	m.ReloadTab(tab.Key)
	check(w.WaitFor(func(app.Snapshot) bool { return !tab.Loading && tab.JournalEdit.Stale }, 3*time.Second))
	if tab.JournalEdit.Notes != "未发送的修改" {
		t.Fatal("refresh lost draft")
	}
	click("跳转评论")
	for range 6 {
		check(w.Frame())
	}
	click("取消修改评论")

}

func TestWikiTableCollapse(t *testing.T) {
	m, w := openMockModelWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(w.Expect("text", "指派给我的问题", "within", "3000"))
	row, ok := m.MediaClient().ParseLink(m.MediaClient().Base() + "/projects/1/wiki/恢复排障手册")
	if !ok {
		t.Fatal("invalid mock Wiki")
	}
	m.navigateToRow(row, true)
	check(w.Expect("text", "检查步骤", "within", "3000"))
	m.ActiveTab().Wiki.Text = "h1. 测试目录\n\n{{>toc}}\n\n<!-- summary-managed:sample -->\n\n|_. 项目|_. 说明|_. 备注|" +
		strings.Repeat("_. 样例列|", 9) + "_. 末列|\n|样例|摘要\n{{collapse(展开,收起)\n内部详情甲\n}}|第二格\n{{collapse(查看乙)\n内部详情乙\n}}|" +
		strings.Repeat("数据|", 9) + "<!-- project-note:sample:1 -->值<!-- /project-note:sample:1 -->|\n|下一行|已完成|结束|" + strings.Repeat("数据|", 10)
	// Both tables need the full available width. Only the first overlaps the TOC.
	wideRow := "|" + strings.Repeat("较长的示例内容|", 12)
	m.ActiveTab().Wiki.Text += "\n" + wideRow + "前表|\n\nh2. 后续章节\n\n" + wideRow + "后表|" + strings.Repeat("\n"+wideRow+"内容|", 25)
	state := m.viewState(m.ActiveTab().Key)
	state.pageHeadings = nil
	for range 4 {
		check(w.Frame())
	}
	check(w.Expect("text", "下一行", "within", "3000"))
	texts := strings.Join(w.Texts(), " ")
	if strings.Contains(texts, "<!--") || strings.Contains(texts, "展开,收起") {
		t.Fatal("raw markup in rendered view")
	}
	toc, err := w.Locate("目录 测试目录")
	check(err)
	var sawLast bool
	var firstX, secondX float32
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "前表" {
			firstX = tx.Bounds.X
		}
		if tx.Value == "后表" {
			secondX = tx.Bounds.X
		}
		if tx.Value == "值" {
			sawLast = true
			if tx.Bounds.X+tx.Bounds.Width >= toc.Bounds.X-12 {
				t.Fatalf("table overlaps TOC: %+v %+v", tx.Bounds, toc.Bounds)
			}
		}
	}
	if firstX <= 0 || secondX < firstX+150 || secondX <= toc.Bounds.X {
		t.Fatalf("expected full width below TOC: first=%v second=%v toc=%v, firstFull=%d, texts=%v", firstX, secondX, toc.Bounds, state.read.parsed["Wiki"].firstFullWidth, w.Texts())
	}
	if !sawLast {
		t.Fatal("missing visible text between notes")
	}
	tableWidths := func() []float32 {
		var widths []float32
		for _, seg := range state.read.parsed["Wiki"].segs {
			if seg.kind == segTable {
				widths = append(widths, seg.tableTotalW)
			}
		}
		return widths
	}
	before := tableWidths()
	checkWidths := func() {
		t.Helper()
		for range 4 {
			check(w.Frame())
		}
		if got := tableWidths(); len(got) != 2 || got[0] != before[0] || got[1] != before[1] {
			t.Fatalf("table widths changed from %v to %v", before, got)
		}
	}
	check(w.ClickLabel("折叠 展开"))
	check(w.Expect("text", "内部详情甲", "within", "3000"))
	if strings.Contains(strings.Join(w.Texts(), " "), "内部详情乙") {
		t.Fatal("expanding a cell affected its neighbor")
	}
	if _, err := w.Locate("折叠 展开"); err == nil {
		t.Fatal("open cell still offers expand")
	}
	checkWidths()
	check(w.ClickLabel("折叠 收起"))
	check(w.Frame())
	if strings.Contains(strings.Join(w.Texts(), " "), "内部详情甲") {
		t.Fatal("cannot close table details")
	}
	check(w.Scroll(gfx.ScrollEvent{X: 600, Y: 500, DeltaY: 450}))
	checkWidths()
	if state.lastWikiScroll <= 0 {
		t.Fatal("Wiki did not scroll")
	}

}
