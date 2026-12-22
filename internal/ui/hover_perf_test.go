//go:build dev && mock && vivahead

package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
)

func TestHoverZeroStructuralChurnAndTooltips(t *testing.T) {
	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }

	expect("指派给我的问题")
	expect("本周工时")
	expect("#8042")

	// 找到并先移到空白处建立稳定基线
	check(w.Move(300, 120))
	check(w.Frame())
	baseSnap := w.Snapshot()
	baseRects := len(baseSnap.Primitives)
	baseLabels := len(baseSnap.Labels)
	if baseRects == 0 || baseLabels == 0 {
		t.Fatalf("unexpected empty baseline snapshot: rects=%d labels=%d", baseRects, baseLabels)
	}

	tooltipText := func() string {
		var b strings.Builder
		for _, l := range w.Snapshot().Labels {
			if l.Layer == v.TooltipLayer {
				b.WriteString(l.Value)
			}
		}
		return b.String()
	}

	targets := []string{
		"GitHub",
		"切换主题",
		"新建工单",
		"刷新全部",
		"自定义布局",
		"设置 指派给我的问题",
		"刷新 指派给我的问题",
		"周一",
		"#8042 网络重连后进度未更新",
		"#8031 验证快照清理逻辑",
	}

	locatePrefix := func(label string) gfx.Hit {
		t.Helper()
		if h, err := w.Locate(label); err == nil {
			return h
		}
		for _, h := range w.Snapshot().Hits {
			if strings.HasPrefix(h.Label, label) {
				return h
			}
		}
		t.Fatalf("missing hit target %q", label)
		return gfx.Hit{}
	}

	for _, name := range targets {
		hit := locatePrefix(name)
		cx := hit.Bounds.X + hit.Bounds.Width/2
		cy := hit.Bounds.Y + hit.Bounds.Height/2
		check(w.Move(cx, cy))
		check(w.Frame())

		if tip := tooltipText(); tip != "" {
			t.Fatalf("hovering %q popped tooltip immediately before delay: %q", name, tip)
		}
		snap := w.Snapshot()
		if len(snap.Primitives) != baseRects {
			t.Fatalf("hovering %q changed primitive count: got %d, want %d", name, len(snap.Primitives), baseRects)
		}
		if len(snap.Labels) != baseLabels {
			t.Fatalf("hovering %q changed label count: got %d, want %d", name, len(snap.Labels), baseLabels)
		}
	}

	// 停留在 GitHub 按钮上超过 350ms 后，Tooltip 应正常出现
	ghHit := locatePrefix("GitHub")
	check(w.Move(ghHit.Bounds.X+ghHit.Bounds.Width/2, ghHit.Bounds.Y+ghHit.Bounds.Height/2))
	check(w.Frame())
	if tip := tooltipText(); tip != "" {
		t.Fatalf("expected no immediate tooltip on GitHub, got %q", tip)
	}
	check(w.Driver().Advance(400 * time.Millisecond))
	check(w.Frame())
	if tip := tooltipText(); !strings.Contains(tip, "RedDesk GitHub 主页") {
		t.Fatalf("expected delayed tooltip on GitHub after 400ms, got %q", tip)
	}

	// 移回空白区域后 Tooltip 消失且实例数恢复基线
	check(w.Move(300, 120))
	check(w.Frame())
	if tip := tooltipText(); tip != "" {
		t.Fatalf("expected tooltip dismissed after moving away, got %q", tip)
	}
	afterSnap := w.Snapshot()
	if len(afterSnap.Primitives) != baseRects || len(afterSnap.Labels) != baseLabels {
		t.Fatalf("counts did not return to baseline: primitives=%d/%d labels=%d/%d",
			len(afterSnap.Primitives), baseRects, len(afterSnap.Labels), baseLabels)
	}

	// 悬停「搜索」弹出快速跳转 -> Escape 关闭 -> 移开再移回仍可重新弹出 -> 点击进入搜索页
	sHit := locatePrefix("搜索")
	sx, sy := sHit.Bounds.X+sHit.Bounds.Width/2, sHit.Bounds.Y+sHit.Bounds.Height/2
	check(w.Move(sx, sy))
	check(w.Frame())
	expect("快速跳转（点击图标打开搜索）")

	check(w.Driver().Key(gfx.KeyEscape, 0))
	check(w.Frame())
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "快速跳转（点击图标打开搜索）" {
			t.Fatal("expected quick jump closed after Escape")
		}
	}

	check(w.Move(300, 120))
	check(w.Frame())
	check(w.Move(sx, sy))
	check(w.Frame())
	expect("快速跳转（点击图标打开搜索）")

	check(w.ClickLabel("搜索"))
	check(w.Frame())
	expect("尚未执行搜索")
}
