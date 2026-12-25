//go:build dev && mock && vivahead

package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/theme"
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
	expect("7 h")
	expect("周一")

	// 找到并先移到空白处建立稳定基线
	check(w.Move(300, 120))
	check(w.Frame())
	baseSnap := w.Snapshot()
	baseRects := len(baseSnap.Primitives)
	baseLabels := len(baseSnap.Labels)
	if baseRects == 0 || baseLabels == 0 {
		t.Fatalf("unexpected empty baseline snapshot: rects=%d labels=%d", baseRects, baseLabels)
	}
	if baseRects > 460 {
		t.Fatalf("expected baseline primitive count <= 460 after removing rounded card clip, got %d", baseRects)
	}
	baseColors := make([]gfx.Color, baseRects)
	for i, p := range baseSnap.Primitives {
		baseColors[i] = p.Color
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

		// 移回空白区域后实例数、文本数与全部图元颜色均应立即恢复基线，无高亮残留
		check(w.Move(300, 120))
		check(w.Frame())
		if tip := tooltipText(); tip != "" {
			t.Fatalf("leaving %q left tooltip visible: %q", name, tip)
		}
		leaveSnap := w.Snapshot()
		if len(leaveSnap.Primitives) != baseRects || len(leaveSnap.Labels) != baseLabels {
			t.Fatalf("leaving %q changed counts: primitives=%d/%d labels=%d/%d",
				name, len(leaveSnap.Primitives), baseRects, len(leaveSnap.Labels), baseLabels)
		}
		for i, p := range leaveSnap.Primitives {
			if p.Color != baseColors[i] {
				t.Fatalf("leaving %q left primitive %d color mismatch: got %+v, want %+v", name, i, p.Color, baseColors[i])
			}
		}
	}

	// 打开 #8042 标签页后切回「我的工作台」，验证 tabStrip 移入高亮与移走立即消退（无 hoverPart 残留）
	check(w.ClickLabel("#8042 网络重连后进度未更新"))
	check(w.Frame())
	expect("示例项目")
	check(w.ClickLabel("我的工作台"))
	check(w.Frame())
	expect("指派给我的问题")

	var tab8042 gfx.Hit
	for _, h := range w.Snapshot().Hits {
		if h.Role == gfx.RoleTab && strings.HasPrefix(h.Label, "#8042") {
			tab8042 = h
			break
		}
	}
	if tab8042.Bounds.Width <= 0 {
		t.Fatal("missing #8042 tab hit")
	}
	tabBgAt := func(bounds gfx.Rect) (gfx.Color, bool) {
		for _, p := range w.Snapshot().Primitives {
			if p.Bounds == bounds {
				return p.Color, true
			}
		}
		return gfx.Color{}, false
	}
	check(w.Move(300, 200))
	check(w.Frame())
	if bg, ok := tabBgAt(tab8042.Bounds); !ok || bg != theme.Faint {
		t.Fatalf("expected resting #8042 tab background %+v, got ok=%v bg=%+v", theme.Faint, ok, bg)
	}
	tx := tab8042.Bounds.X + tab8042.Bounds.Width/3
	ty := tab8042.Bounds.Y + tab8042.Bounds.Height/2
	check(w.Move(tx, ty))
	check(w.Frame())
	if bg, ok := tabBgAt(tab8042.Bounds); !ok || bg != theme.Blue {
		t.Fatalf("expected hovered #8042 tab background %+v, got ok=%v bg=%+v", theme.Blue, ok, bg)
	}
	check(w.Move(300, 200))
	check(w.Frame())
	if bg, ok := tabBgAt(tab8042.Bounds); !ok || bg != theme.Faint {
		t.Fatalf("expected #8042 tab background restored to %+v after leaving to dashboard, got ok=%v bg=%+v", theme.Faint, ok, bg)
	}
	// 短/长标签停留检查：未截断不弹多余 Tooltip；若截断则移走后立即消失
	check(w.Move(tx, ty))
	check(w.Driver().Advance(400 * time.Millisecond))
	check(w.Frame())
	truncated8042 := false
	for _, txItem := range w.Snapshot().Texts {
		if strings.HasPrefix(txItem.Value, "#8042") && strings.Contains(txItem.Value, "…") {
			truncated8042 = true
			break
		}
	}
	if !truncated8042 {
		if tip := tooltipText(); tip != "" {
			t.Fatalf("expected no tooltip for untruncated #8042 tab, got %q", tip)
		}
	} else {
		check(w.Move(300, 200))
		check(w.Frame())
		if tip := tooltipText(); tip != "" {
			t.Fatalf("expected truncated tab tooltip dismissed after leaving, got %q", tip)
		}
	}
	// 关闭 #8042 标签（标题栏会新增「最近关闭」图标按钮）后记录新的基线再测 Tooltip 与快速跳转
	check(w.ClickLabel("关闭 #8042 网络重连后进度未更新"))
	check(w.Frame())
	check(w.Move(300, 120))
	check(w.Frame())
	baseSnapAfterClose := w.Snapshot()
	baseRectsAfterClose := len(baseSnapAfterClose.Primitives)
	baseLabelsAfterClose := len(baseSnapAfterClose.Labels)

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
	if len(afterSnap.Primitives) != baseRectsAfterClose || len(afterSnap.Labels) != baseLabelsAfterClose {
		t.Fatalf("counts did not return to baseline: primitives=%d/%d labels=%d/%d",
			len(afterSnap.Primitives), baseRectsAfterClose, len(afterSnap.Labels), baseLabelsAfterClose)
	}

	// 悬停「搜索」弹出快速跳转 -> 直接移向 GitHub 按钮立即关闭（无需等待延迟）
	sHit := locatePrefix("搜索")
	sx, sy := sHit.Bounds.X+sHit.Bounds.Width/2, sHit.Bounds.Y+sHit.Bounds.Height/2
	check(w.Move(sx, sy))
	check(w.Frame())
	expect("快速跳转（点击图标打开搜索）")

	ghHit = locatePrefix("GitHub")
	check(w.Move(ghHit.Bounds.X+ghHit.Bounds.Width/2, ghHit.Bounds.Y+ghHit.Bounds.Height/2))
	check(w.Frame())
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "快速跳转（点击图标打开搜索）" {
			t.Fatal("expected quick jump closed immediately after moving to another button")
		}
	}

	// 再次悬停「搜索」弹出快速跳转 -> Escape 关闭 -> 移开再移回仍可重新弹出 -> 点击进入搜索页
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

func TestWeekTimeExpandedHoverPerformance(t *testing.T) {
	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }
	tooltipText := func() string {
		var b strings.Builder
		for _, l := range w.Snapshot().Labels {
			if l.Layer == v.TooltipLayer {
				b.WriteString(l.Value)
			}
		}
		return b.String()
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
	verifyHoverRoundtrip := func(phase string, targets []string) {
		t.Helper()
		check(w.Move(300, 120))
		check(w.Frame())
		baseSnap := w.Snapshot()
		baseRects := len(baseSnap.Primitives)
		baseLabels := len(baseSnap.Labels)
		if baseRects == 0 || baseLabels == 0 {
			t.Fatalf("%s: unexpected empty baseline snapshot: rects=%d labels=%d", phase, baseRects, baseLabels)
		}
		baseColors := make([]gfx.Color, baseRects)
		for i, p := range baseSnap.Primitives {
			baseColors[i] = p.Color
		}
		for _, name := range targets {
			hit := locatePrefix(name)
			cx := hit.Bounds.X + hit.Bounds.Width/2
			cy := hit.Bounds.Y + hit.Bounds.Height/2
			check(w.Move(cx, cy))
			check(w.Frame())
			if tip := tooltipText(); tip != "" {
				t.Fatalf("%s: hovering %q popped tooltip immediately before delay: %q", phase, name, tip)
			}
			snap := w.Snapshot()
			if len(snap.Primitives) != baseRects {
				t.Fatalf("%s: hovering %q changed primitive count: got %d, want %d", phase, name, len(snap.Primitives), baseRects)
			}
			if len(snap.Labels) != baseLabels {
				t.Fatalf("%s: hovering %q changed label count: got %d, want %d", phase, name, len(snap.Labels), baseLabels)
			}
			check(w.Move(300, 120))
			check(w.Frame())
			if tip := tooltipText(); tip != "" {
				t.Fatalf("%s: leaving %q left tooltip visible: %q", phase, name, tip)
			}
			leaveSnap := w.Snapshot()
			if len(leaveSnap.Primitives) != baseRects || len(leaveSnap.Labels) != baseLabels {
				t.Fatalf("%s: leaving %q changed counts: primitives=%d/%d labels=%d/%d",
					phase, name, len(leaveSnap.Primitives), baseRects, len(leaveSnap.Labels), baseLabels)
			}
			for i, p := range leaveSnap.Primitives {
				if p.Color != baseColors[i] {
					t.Fatalf("%s: leaving %q left primitive %d color mismatch: got %+v, want %+v", phase, name, i, p.Color, baseColors[i])
				}
			}
		}
	}

	expect("指派给我的问题")
	expect("本周工时")
	expect("#8042")
	expect("7 h")
	expect("周一")

	// 展开「周一」当天工时明细并确认明细行与编辑按钮就绪
	check(w.ClickLabel("周一"))
	check(w.Frame())
	expect("排查重连进度同步")
	_ = locatePrefix("编辑工时 101")

	check(w.Move(300, 120))
	check(w.Frame())
	expandedRects := len(w.Snapshot().Primitives)
	if expandedRects > 520 {
		t.Fatalf("expected expanded week-time primitive count <= 520, got %d", expandedRects)
	}

	verifyHoverRoundtrip("expanded", []string{
		"周一",
		"周二",
		"#8042 ",
		"编辑工时 101",
		"刷新 本周工时",
		"#8042 网络重连后进度未更新",
		"自定义布局",
		"GitHub",
	})

	// 停留「周一」400ms 不应弹出多余 Tooltip
	monHit := locatePrefix("周一")
	check(w.Move(monHit.Bounds.X+monHit.Bounds.Width/2, monHit.Bounds.Y+monHit.Bounds.Height/2))
	check(w.Driver().Advance(400 * time.Millisecond))
	check(w.Frame())
	if tip := tooltipText(); tip != "" {
		t.Fatalf("expected no tooltip on 周一 button after 400ms, got %q", tip)
	}

	// 停留工时明细工单链接 400ms：未截断不弹 Tooltip；若被截断则移开后立即消失
	linkHit := locatePrefix("#8042 ")
	check(w.Move(linkHit.Bounds.X+linkHit.Bounds.Width/2, linkHit.Bounds.Y+linkHit.Bounds.Height/2))
	check(w.Driver().Advance(400 * time.Millisecond))
	check(w.Frame())
	truncatedLink := false
	for _, tx := range w.Snapshot().Texts {
		if strings.HasPrefix(tx.Value, "#8042 ") && strings.Contains(tx.Value, "…") && tx.Bounds.Y >= linkHit.Bounds.Y && tx.Bounds.Y <= linkHit.Bounds.Y+linkHit.Bounds.Height {
			truncatedLink = true
			break
		}
	}
	if !truncatedLink {
		if tip := tooltipText(); tip != "" {
			t.Fatalf("expected no tooltip for untruncated week-time link, got %q", tip)
		}
	} else {
		check(w.Move(300, 120))
		check(w.Frame())
		if tip := tooltipText(); tip != "" {
			t.Fatalf("expected truncated week-time link tooltip dismissed after leaving, got %q", tip)
		}
	}

	// 点击编辑工时弹出无边框弹窗，校验悬停与移开无图元/文本抖动及高亮残留，并验证删除二次确认交互
	check(w.ClickLabel("编辑工时 101"))
	check(w.Frame())
	expect("编辑工时")
	expect("= 3.5 h")
	expect("示例项目")
	if _, err := w.Locate("保存工时"); err != nil {
		t.Fatalf("missing 保存工时 button in modal: %v", err)
	}
	verifyHoverRoundtrip("modal", []string{
		"编辑工时日期",
		"删除工时",
		"取消编辑工时",
		"保存工时",
	})

	// 点击删除切换为二次确认条，再取消确认
	check(w.ClickLabel("删除工时"))
	check(w.Frame())
	expect("确认删除这条工时记录？")
	check(w.ClickLabel("取消删除工时"))
	check(w.Frame())
	_ = locatePrefix("删除工时")

	// 关闭弹窗并收起「周一」，然后点击「刷新全部」等待刷新完成，再次全量校验工作台控件悬停与移开
	check(w.ClickLabel("取消编辑工时"))
	check(w.Frame())
	check(w.ClickLabel("周一"))
	check(w.Frame())
	for _, tx := range w.Snapshot().Texts {
		if tx.Value == "排查重连进度同步" {
			t.Fatal("expected 周一 details collapsed after clicking 周一 again")
		}
	}

	check(w.ClickLabel("刷新全部"))
	check(w.Frame())
	expect("#8042")
	expect("7 h")
	verifyHoverRoundtrip("after-collapse-and-refresh", []string{
		"刷新全部",
		"自定义布局",
		"设置 指派给我的问题",
		"刷新 指派给我的问题",
		"刷新 本周工时",
		"周一",
		"#8042 网络重连后进度未更新",
		"GitHub",
		"切换主题",
	})
}

func TestRightTOCPlacementAndJump(t *testing.T) {
	m, w := openMockModelWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }

	// 通过搜索打开 mock Wiki 页面（包含 {{>toc}}）
	expect("指派给我的问题")
	check(w.ClickLabel("搜索"))
	expect("尚未执行搜索")
	check(w.Type("恢复排障手册"))
	check(w.ClickLabel("button:搜索"))
	expect("Wiki  1")
	check(w.ClickLabel("Wiki  1"))
	expect("恢复排障手册")
	check(w.ClickLabel("恢复排障手册"))
	expect("目录")
	expect("检查步骤")

	tocHit, err := w.Locate("目录 检查步骤")
	if err != nil {
		t.Fatalf("missing right TOC item: %v", err)
	}
	var bodyY float32
	var bodyX float32 = -1
	for _, tx := range w.Snapshot().Texts {
		if strings.Contains(tx.Value, "检查步骤") && tx.Bounds.X < tocHit.Bounds.X {
			bodyY = tx.Bounds.Y + tx.Bounds.Height/2
			bodyX = tx.Bounds.X
			break
		}
	}
	if bodyX < 0 || tocHit.Bounds.X <= bodyX+200 {
		t.Fatalf("expected right TOC placed to the right of body content: bodyX=%v tocBounds=%+v", bodyX, tocHit.Bounds)
	}

	const marker = "标题链接 检查步骤"
	check(w.Move(bodyX+180, bodyY))
	check(w.Frame())
	hit, err := w.Locate(marker)
	check(err)
	if hit.Bounds.X <= bodyX || hit.Bounds.X >= bodyX+180 {
		t.Fatalf("anchor away from heading: %v", hit.Bounds)
	}
	check(w.Move(hit.Bounds.X+10, hit.Bounds.Y+8))
	check(w.Frame())
	// 左键点击跳转并高亮标题
	check(w.ClickLabel(marker))
	check(w.Frame())
	if st := m.viewState(m.ActiveTab().Key); st.highlightHeadingIdx < 0 {
		t.Fatal("expected left-click on heading anchor to jump and highlight heading")
	}
	// 右键点击弹出「复制链接」菜单并复制到剪贴板，显示顶部悬浮提示
	check(w.Move(hit.Bounds.X+10, hit.Bounds.Y+8))
	check(w.Frame())
	hit, err = w.Locate(marker)
	check(err)
	check(w.Driver().ClickButton(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2, gfx.PointerButtonSecondary))
	check(w.Frame())
	expect("复制链接")
	check(w.ClickLabel("复制链接"))
	expect("已复制链接")
	if !strings.HasSuffix(w.Driver().Clipboard(), "#%E6%A3%80%E6%9F%A5%E6%AD%A5%E9%AA%A4") {
		t.Fatalf("heading link: %q", w.Driver().Clipboard())
	}
	check(w.Move(10, 10))
	check(w.Frame())
	if _, err := w.Locate(marker); err == nil {
		t.Fatal("marker still visible after exit")
	}
	// 点击目录项可正常触发跳转高亮
	check(w.ClickLabel("目录 检查步骤"))
	check(w.Frame())
	expect("恢复排障手册")
	// 鼠标悬停在标题锚点 ¶ 上按下 M4 侧键后退，应能返回搜索页
	check(w.Move(bodyX+180, bodyY))
	check(w.Frame())
	hit, err = w.Locate(marker)
	check(err)
	if hit.ID.Scope() == 0 {
		t.Fatalf("expected heading anchor hit ID in page scope, got %v", hit.ID)
	}
	check(w.Driver().ClickButton(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2, gfx.PointerButtonBack))
	check(w.Frame())
	expect("Wiki  1")
}

func TestMouseBackOnInlineImage(t *testing.T) {
	m, w := openMockModelWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }

	expect("指派给我的问题")
	expect("网络重连后进度未更新")
	check(w.ClickLabel("网络重连后进度未更新"))
	expect("相关的问题 (1)")

	// 等待描述区非链接内嵌图片的光标覆写命中区渲染完成
	var imgHit gfx.Hit
	check(w.WaitFor(func(snap app.Snapshot) bool {
		for _, h := range snap.Hits {
			if h.Role == gfx.RoleGroup && h.Cursor == gfx.PointerCursorDefault && h.Label == "" && h.Bounds.Width >= 50 && h.Bounds.Height >= 8 {
				imgHit = h
				return true
			}
		}
		return false
	}, 3*time.Second))
	if imgHit.ID.Scope() == 0 {
		t.Fatalf("expected inline image hit ID in page scope, got %v", imgHit.ID)
	}
	// 在图片区域中心按下 M4 后退，应返回工作台
	check(w.Driver().ClickButton(imgHit.Bounds.X+imgHit.Bounds.Width/2, imgHit.Bounds.Y+imgHit.Bounds.Height/2, gfx.PointerButtonBack))
	check(w.Frame())
	if m.ActiveTab() == nil || m.ActiveTab().Key != "dashboard" {
		t.Fatalf("expected M4 back on inline image to return to dashboard, got %+v", m.ActiveTab())
	}
}
