//go:build dev && mock && vivahead

package ui

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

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
	window := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, window.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(window.Expect("text", text, "within", "3000")) }
	click := func(label string) { t.Helper(); check(window.ClickLabel(label)) }
	expect("任务属性")
	click("关于")
	expect("关于与更新")
	click("返回")
	click("加载下一页")
	expect("增加备份一致性检查")
	click("筛选")
	click("保存预设")
	click("预设名称")
	check(window.Type("Today"))
	click("保存")
	expect("预设已保存")
	click("Today")
	expect("任务属性")
	click("断开")
	expect("重新连接示例")
	click("重新连接示例")
	expect("任务属性")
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
	check(w.ClickLabel("关联  1"))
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

func TestRichReading(t *testing.T) {
	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err, w.Texts())
		}
	}
	check(w.Expect("text", "任务属性", "within", "3000"))
	check(w.WaitFor(func(snapshot app.Snapshot) bool {
		for _, l := range snapshot.Labels {
			if l.BitmapWidth == 280 && l.BitmapHeight == 12 {
				return true
			}
		}
		return false
	}, 2*time.Second))
	check(w.ClickLabel("原文"))
	check(w.Expect("text", "!{width: 80%}progress.png(进度)!", "within", "2000"))
	check(w.ClickLabel("原文"))
	check(w.ClickLabel("附件  2"))
	check(w.Expect("text", "progress.png", "within", "2000"))
}
