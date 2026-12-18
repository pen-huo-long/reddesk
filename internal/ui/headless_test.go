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

func TestHeadless(t *testing.T) {
	origOpen := openExternalURL
	var openedURL string
	openExternalURL = func(raw string) error {
		openedURL = raw
		return nil
	}
	t.Cleanup(func() { openExternalURL = origOpen })

	window := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, window.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(window.Expect("text", text, "within", "3000")) }
	click := func(label string) { t.Helper(); check(window.ClickLabel(label)) }

	// 默认左侧顶部应显示“我的待办”，且右上角是头像菜单而非独立“关于/断开/我的待办”按钮
	expect("我的待办")
	expect("任务属性")

	// 测试浏览器打开按钮
	click("浏览器打开")
	if !strings.HasSuffix(openedURL, "/issues/8042") {
		t.Fatalf("openedURL = %q, want suffix /issues/8042", openedURL)
	}

	// 测试头像菜单打开关于与更新
	click("用户菜单")
	expect("关于与更新")
	click("关于与更新")
	expect("关于与更新")
	click("返回")

	// 分页加载
	click("加载下一页")
	expect("增加备份一致性检查")

	// 测试多选筛选与预设保存及“查询”按钮
	click("筛选")
	click("选择状态")
	click("处理中")
	click("新建")
	click("完成")
	click("保存预设")
	click("预设名称")
	check(window.Type("Today"))
	click("保存")
	expect("预设已保存")
	click("查询")
	expect("任务属性")

	// 默认保留筛选条件：搜索后应保留筛选条件并展示“返回待办”按钮，点“返回待办”回到待办列表
	click("textfield:搜索")
	check(window.Type("重连"))
	click("button:搜索")
	expect("“重连”  ·  处理中/新建")
	expect("返回待办")
	click("返回待办")
	expect("我的待办")

	// 断开与重连后保留预设
	click("用户菜单")
	click("断开连接")
	expect("重新连接示例")
	click("重新连接示例")
	expect("我的待办")
	click("预设")
	expect("Today")
}

func TestSidebarLayout(t *testing.T) {
	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	expect := func(label string) { t.Helper(); check(w.Expect("text", label, "within", "3000")) }
	bounds := func(label string) gfx.Rect { t.Helper(); hit, err := w.Locate(label); check(err); return hit.Bounds }
	drag := func(x float32) {
		t.Helper()
		bar := bounds("调整列表宽度")
		y := bar.Y + 40
		check(w.Press(bar.X+bar.Width/2, y))
		check(w.Move(x, y))
		check(w.Release(x, y))
		check(w.Frame())
	}
	assertLayout := func(width, want float32) {
		t.Helper()
		bar := bounds("调整列表宽度")
		if bar.X != want || width-bar.X-bar.Width < minDetailWidth {
			t.Fatalf("window %.0f: splitter %+v, want sidebar %.0f", width, bar, want)
		}
		for _, label := range []string{"筛选", "预设"} {
			b := bounds(label)
			if b.X < 0 || b.X+b.Width > bar.X {
				t.Fatalf("%s outside sidebar: %+v, splitter %+v", label, b, bar)
			}
		}
	}
	expect("任务属性")
	check(w.Resize(960, 700))
	drag(50)
	assertLayout(960, minSidebarWidth)
	// The child has a title wider than the whole window.
	check(w.ClickLabel("关联  3"))
	check(w.ClickLabel("子任务  #8031"))
	expect("任务属性")
	assertLayout(960, minSidebarWidth)
	check(w.ClickLabel("专注阅读"))
	check(w.ClickLabel("显示列表"))
	assertLayout(960, minSidebarWidth)
	check(w.Resize(1280, 850))
	drag(504)
	assertLayout(1280, 500)
	check(w.Resize(960, 700))
	assertLayout(960, 960-minDetailWidth-bounds("调整列表宽度").Width)
	check(w.Resize(1280, 850))
	assertLayout(1280, 500)
}

func TestRichReadingAndDetails(t *testing.T) {
	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }
	check(w.Expect("text", "任务属性", "within", "3000"))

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
	check(w.ClickLabel("评论  5"))
	expect("请在演示环境验证。")
	if _, err := w.Locate("Vertical scrollbar"); err != nil {
		t.Fatalf("expected Vertical scrollbar in 评论 tab: %v", err)
	}
	for _, tx := range w.Snapshot().Texts {
		if strings.Contains(tx.Value, "status_id") {
			t.Fatalf("activity field change should be hidden by default")
		}
	}
	check(w.ClickLabel("展开动态 (6)"))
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
