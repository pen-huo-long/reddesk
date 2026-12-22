package ui

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/store"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

const (
	gridGap     float32 = 12
	gridRowUnit float32 = 86
)

type gridActionKind uint8

const (
	gridActionNone gridActionKind = iota
	gridActionLayout
	gridActionWidgets
	gridActionRemove
)

type gridEvent struct {
	kind    gridActionKind
	id      string
	col     int
	row     int
	colSpan int
	rowSpan int
	widgets []store.Widget
}

type gridDragMode uint8

const (
	gridDragNone gridDragMode = iota
	gridDragMove
	gridDragResize
)

type dashboardGrid struct {
	widgets   []store.Widget
	totalRows int
	origin    gfx.Point
	cellW     float32
	hoverPart int

	mode            gridDragMode
	orig            store.Widget
	dragOrigWidgets []store.Widget
	previewWidgets  []store.Widget
	candidate       store.Widget
	valid           bool
	startX          float32
	startY          float32
	pending         gridEvent

	handlers v.Handlers
	drawFn   func(*v.DrawContext)
	prepared bool
}

func newDashboardGrid() *dashboardGrid {
	return &dashboardGrid{hoverPart: -1}
}

func (g *dashboardGrid) prepare() {
	if g.prepared {
		return
	}
	g.prepared = true
	g.handlers.Pointer = g.pointer
	g.drawFn = g.draw
}

func (g *dashboardGrid) takeEvent() gridEvent {
	ev := g.pending
	g.pending = gridEvent{}
	return ev
}

func (g *dashboardGrid) View(widgets []store.Widget, totalRows int) v.Box {
	g.prepare()
	g.widgets = append(g.widgets[:0], widgets...)
	g.totalRows = totalRows
	return v.Control("工作台布局编辑器", &g.handlers).Fill().Draw(g.drawFn)
}

func (g *dashboardGrid) rectFor(origin gfx.Point, cellW float32, col, row, colSpan, rowSpan int) gfx.Rect {
	stepX := cellW + gridGap
	stepY := gridRowUnit + gridGap
	return gfx.Rect{
		X:      origin.X + float32(col)*stepX,
		Y:      origin.Y + float32(row)*stepY,
		Width:  max(float32(colSpan)*cellW+float32(colSpan-1)*gridGap, 0),
		Height: max(float32(rowSpan)*gridRowUnit+float32(rowSpan-1)*gridGap, 0),
	}
}

func (g *dashboardGrid) pointer(event gfx.PointerEvent) gfx.EventResult {
	parts := g.handlers.Parts()
	part, on := event.Target.In(parts)
	switch event.Kind {
	case gfx.PointerExit:
		if g.hoverPart == -1 {
			return gfx.EventResult{}
		}
		g.hoverPart = -1
		return gfx.EventResult{Repaint: true}
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary || !on {
			return gfx.EventResult{}
		}
		i := part / 3
		kind := part % 3
		if i < 0 || i >= len(g.widgets) {
			return gfx.EventResult{}
		}
		w := g.widgets[i]
		if kind == 2 {
			g.pending = gridEvent{kind: gridActionRemove, id: w.ID}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		g.orig = w
		g.dragOrigWidgets = slices.Clone(g.widgets)
		g.previewWidgets = nil
		g.candidate = w
		g.valid = true
		g.startX = event.X
		g.startY = event.Y
		if kind == 1 {
			g.mode = gridDragResize
		} else {
			g.mode = gridDragMove
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.PointerMove:
		if g.mode != gridDragNone {
			stepX := max(g.cellW+gridGap, 1)
			stepY := gridRowUnit + gridGap
			dCol := int(math.Round(float64((event.X - g.startX) / stepX)))
			dRow := int(math.Round(float64((event.Y - g.startY) / stepY)))
			if g.mode == gridDragMove {
				cand := g.orig
				cand.Col = min(max(g.orig.Col+dCol, 0), store.GridCols-cand.ColSpan)
				cand.Row = max(g.orig.Row+dRow, 0)
				g.candidate = cand
				g.valid = store.CanPlaceWidget(g.dragOrigWidgets, cand, g.orig.ID)
			} else {
				targetColSpan := min(max(g.orig.ColSpan+dCol, store.MinWidgetCols), store.GridCols-g.orig.Col)
				targetRowSpan := max(g.orig.RowSpan+dRow, store.MinWidgetRows)
				if resolved, ok := store.ResolveWidgetResize(g.dragOrigWidgets, g.orig.ID, targetColSpan, targetRowSpan); ok {
					g.previewWidgets = resolved
					g.valid = true
					for _, rw := range resolved {
						if rw.ID == g.orig.ID {
							g.candidate = rw
							break
						}
					}
				} else {
					g.valid = false
					cand := g.orig
					cand.ColSpan = targetColSpan
					cand.RowSpan = targetRowSpan
					g.candidate = cand
				}
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		hover := -1
		if on {
			hover = part
		}
		if hover == g.hoverPart {
			return gfx.EventResult{}
		}
		g.hoverPart = hover
		return gfx.EventResult{Repaint: true}
	case gfx.PointerUp:
		if g.mode == gridDragNone {
			return gfx.EventResult{}
		}
		mode := g.mode
		cand, orig, valid := g.candidate, g.orig, g.valid
		preview := g.previewWidgets
		g.mode = gridDragNone
		g.dragOrigWidgets = nil
		g.previewWidgets = nil
		if mode == gridDragResize && len(preview) > 0 {
			g.pending = gridEvent{kind: gridActionWidgets, widgets: slices.Clone(preview)}
		} else if valid && (cand.Col != orig.Col || cand.Row != orig.Row || cand.ColSpan != orig.ColSpan || cand.RowSpan != orig.RowSpan) {
			g.pending = gridEvent{
				kind:    gridActionLayout,
				id:      orig.ID,
				col:     cand.Col,
				row:     cand.Row,
				colSpan: cand.ColSpan,
				rowSpan: cand.RowSpan,
			}
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{}
}

func (g *dashboardGrid) draw(d *v.DrawContext) {
	canvas := d.Canvas
	parts := g.handlers.Parts()
	g.origin = gfx.Point{X: d.Rect.X, Y: d.Rect.Y}
	g.cellW = (d.Rect.Width - float32(store.GridCols-1)*gridGap) / float32(store.GridCols)
	if g.cellW <= 0 {
		return
	}

	// 顶层仅绘制透明填充的边框与操作手柄，确保下方模块内容始终清晰可见
	displayWidgets := g.widgets
	if g.mode == gridDragResize && len(g.previewWidgets) > 0 {
		displayWidgets = g.previewWidgets
	}
	for i, w := range displayWidgets {
		r := g.rectFor(g.origin, g.cellW, w.Col, w.Row, w.ColSpan, w.RowSpan)
		moveHovered := g.hoverPart == 3*i
		resizeHovered := g.hoverPart == 3*i+1
		removeHovered := g.hoverPart == 3*i+2
		draggingThis := g.mode != gridDragNone && g.orig.ID == w.ID

		borderColor := theme.AccentSoft
		if draggingThis || moveHovered || resizeHovered {
			borderColor = theme.Accent
		}
		canvas.RoundedBorder(r, 10, 1.5, borderColor, gfx.Color{})

		moveCursor := gfx.PointerCursorDefault
		if draggingThis && g.mode == gridDragMove {
			moveCursor = gfx.PointerCursorGrabbing
		}
		canvas.HitWithOptions(parts.At(3*i), r, "移动 "+w.Title, gfx.HitOptions{
			Role:   gfx.RoleButton,
			Cursor: moveCursor,
		})

		// 左下角尺寸标牌与右下角缩放手柄
		badgeText := fmt.Sprintf("%d × %d", w.ColSpan, w.RowSpan)
		badge := gfx.Rect{X: r.X + 10, Y: r.Y + r.Height - 24, Width: 44, Height: 18}
		canvas.Rounded(badge, 4, theme.Blue)
		btw := canvas.TextWidthWeight(badgeText, 11, gfx.WeightSemibold)
		canvas.Label(badgeText, gfx.Rect{X: badge.X + (badge.Width-btw)/2, Y: badge.Y, Width: badge.Width, Height: badge.Height}, gfx.TextStyle{
			Size: 11, Weight: gfx.WeightSemibold, Color: theme.Accent,
		})

		handle := gfx.Rect{X: r.X + r.Width - 26, Y: r.Y + r.Height - 26, Width: 24, Height: 24}
		handleBg := theme.Blue
		if resizeHovered || (draggingThis && g.mode == gridDragResize) {
			handleBg = theme.Accent
		}
		canvas.Rounded(handle, 6, handleBg)
		gripColor := theme.Accent
		if resizeHovered || (draggingThis && g.mode == gridDragResize) {
			gripColor = theme.White
		}
		canvas.DrawIcon(gfx.Icon{ViewBox: 24, Stroke: 2.2, Cap: gfx.CapRound, Commands: []gfx.PathCommand{
			gfx.MoveTo(18, 10), gfx.LineTo(10, 18),
			gfx.MoveTo(18, 15), gfx.LineTo(15, 18),
		}}, handle, gripColor)
		canvas.HitWithOptions(parts.At(3*i+1), handle, "缩放 "+w.Title, gfx.HitOptions{
			Role:   gfx.RoleButton,
			Cursor: gfx.PointerCursorResizeNWSE,
		})

		// 右上角移除按钮
		rem := gfx.Rect{X: r.X + r.Width - 30, Y: r.Y + 8, Width: 22, Height: 22}
		remBg := theme.White
		remInk := theme.InkMuted
		if removeHovered {
			remBg = theme.Warn
			remInk = theme.White
		}
		canvas.RoundedBorder(rem, 6, 1, theme.Border, remBg)
		canvas.DrawIcon(tabCloseIcon, gfx.Rect{X: rem.X + 4, Y: rem.Y + 4, Width: 14, Height: 14}, remInk)
		canvas.HitWithOptions(parts.At(3*i+2), rem, "移除 "+w.Title, gfx.HitOptions{
			Role: gfx.RoleButton,
		})
	}

	// 拖拽/缩放时的实时吸附预览框
	if g.mode != gridDragNone {
		pr := g.rectFor(g.origin, g.cellW, g.candidate.Col, g.candidate.Row, g.candidate.ColSpan, g.candidate.RowSpan)
		fill := theme.AccentSoft
		stroke := theme.Accent
		tip := fmt.Sprintf("%d × %d", g.candidate.ColSpan, g.candidate.RowSpan)
		if !g.valid {
			fill = theme.WarnBg
			stroke = theme.Warn
			if g.mode == gridDragResize {
				tip = "已达最小尺寸"
			} else {
				tip = "不可重叠"
			}
		}
		canvas.RoundedBorder(pr, 10, 2, stroke, fill)
		pillW := float32(72)
		if !g.valid {
			pillW = 96
		}
		pill := gfx.Rect{
			X:      pr.X + (pr.Width-pillW)/2,
			Y:      pr.Y + (pr.Height-26)/2,
			Width:  pillW,
			Height: 26,
		}
		canvas.Rounded(pill, 13, stroke)
		ptw := canvas.TextWidthWeight(tip, 12, gfx.WeightSemibold)
		canvas.Label(tip, gfx.Rect{X: pill.X + (pill.Width-ptw)/2, Y: pill.Y, Width: pill.Width, Height: pill.Height}, gfx.TextStyle{
			Size: 12, Weight: gfx.WeightSemibold, Color: theme.White,
		})
	}
}

func (m *model) widgetCandidates() []store.Widget {
	candidates := []store.Widget{
		{ID: "builtin:assigned", Kind: store.WidgetAssigned, Title: "指派给我的问题", Limit: 10},
		{ID: "builtin:week_time", Kind: store.WidgetWeekTime, Title: "本周工时"},
		{ID: "builtin:authored", Kind: store.WidgetAuthored, Title: "我创建的问题", Limit: 10},
		{ID: "builtin:watched", Kind: store.WidgetWatched, Title: "我关注的问题", Limit: 10},
	}
	for _, p := range m.Presets {
		candidates = append(candidates, store.Widget{
			ID:     "preset:" + p.Name,
			Kind:   store.WidgetPreset,
			Title:  "预设：" + p.Name,
			Preset: p.Name,
			Limit:  10,
		})
	}
	var addable []store.Widget
	for _, cand := range candidates {
		if !hasWidget(m.Widgets, cand.ID) {
			addable = append(addable, cand)
		}
	}
	return addable
}

func (m *model) dashboardRenderLayout() (items []store.Widget, totalRows int) {
	items = make([]store.Widget, len(m.Widgets))
	copy(items, m.Widgets)
	if !m.customizeOpen && m.selectedTimeDay != "" {
		// 展开本周工时当天明细时临时增高 2 行，并顺延同列下方模块避免遮挡
		extra := 2
		for i := range items {
			if items[i].Kind != store.WidgetWeekTime {
				continue
			}
			wt := items[i]
			items[i].RowSpan += extra
			wtBottom := wt.Row + wt.RowSpan
			for j := range items {
				if j == i {
					continue
				}
				sameCols := items[j].Col < wt.Col+wt.ColSpan && wt.Col < items[j].Col+items[j].ColSpan
				if sameCols && items[j].Row >= wtBottom {
					items[j].Row += extra
				}
			}
		}
	}
	maxRow := 4
	for _, w := range items {
		if end := w.Row + w.RowSpan; end > maxRow {
			maxRow = end
		}
	}
	if m.customizeOpen {
		totalRows = maxRow + 2
	} else {
		totalRows = maxRow
	}
	return items, totalRows
}

func (m *model) dashboardView() {
	if ev := m.grid.takeEvent(); ev.kind != gridActionNone {
		switch ev.kind {
		case gridActionLayout:
			m.UpdateWidgetLayout(ev.id, ev.col, ev.row, ev.colSpan, ev.rowSpan)
		case gridActionWidgets:
			m.ApplyWidgetsLayout(ev.widgets)
		case gridActionRemove:
			m.RemoveWidget(ev.id)
		}
	}

	v.Column().Fill().PadX(24).PadY(18).Gap(14).Children(func() {
		components.Row(func() {
			v.Text("我的工作台").FontSize(22).Bold().Color(theme.Accent)
			if m.customizeOpen {
				components.Small("拖动模块移动位置，拖动右下角调节大小（不可重叠）")
			}
			v.Spacer()
			if m.customizeOpen {
				addBtn := components.SecondaryBox("+ 添加模块")
				if addBtn.Clicked() {
					m.addWidgetMenu = !m.addWidgetMenu
				}
				v.Menu(addBtn, &m.addWidgetMenu, func(menu *v.MenuItems) {
					menu.Align(v.End)
					addable := m.widgetCandidates()
					if len(addable) == 0 {
						menu.Label("已全部添加到工作台")
						return
					}
					menu.Label("选择要添加的模块")
					menu.Separator()
					for _, cand := range addable {
						if menu.Item(cand.Title).Clicked() {
							m.AddWidget(cand)
						}
					}
				})
				if components.Secondary("恢复默认") {
					m.ResetWidgets()
				}
				if components.Hand(v.Button("完成自定义")).Clicked() {
					m.customizeOpen = false
					m.addWidgetMenu = false
				}
			} else {
				if detailIconAction(detailRefreshIcon, "刷新全部", false).Clicked() {
					m.RefreshAllWidgets()
				}
				if components.Secondary("自定义布局") {
					m.customizeOpen = true
					m.addWidgetMenu = false
				}
			}
		})

		if m.Message != "" {
			components.Row(func() {
				v.Wrap(m.Message).Grow(1).Color(theme.Accent)
				if components.Hand(v.Button("×").Ghost()).Clicked() {
					m.Message = ""
				}
			})
		}

		items, totalRows := m.dashboardRenderLayout()
		canvasH := float32(totalRows)*gridRowUnit + float32(max(totalRows-1, 0))*gridGap

		v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12).Children(func() {
			if len(items) == 0 && !m.customizeOpen {
				v.Column().FillWidth().Background(theme.Faint).Radius(10).Pad(24).Gap(8).Items(v.Center).Children(func() {
					components.Small("当前没有工作台模块，点击右上角“自定义布局”添加")
				})
				return
			}
			m.dashboardGridCards(items, canvasH, totalRows)
		})
	})
}

func (m *model) dashboardGridCards(items []store.Widget, canvasH float32, totalRows int) {
	if m.customizeOpen && m.grid.mode == gridDragResize && len(m.grid.previewWidgets) > 0 {
		items = m.grid.previewWidgets
	}
	var measured float32
	if m.grid.cellW > 0 {
		measured = float32(store.GridCols)*m.grid.cellW + float32(store.GridCols-1)*gridGap
	}
	v.Stack().FillWidth().Height(canvasH).Draw(func(d *v.DrawContext) {
		if d.Rect.Width > 0 && math.Abs(float64(measured-d.Rect.Width)) > 1 {
			m.grid.cellW = (d.Rect.Width - float32(store.GridCols-1)*gridGap) / float32(store.GridCols)
			d.Frame.RequestRelayout()
		}
		if m.customizeOpen && d.Rect.Width > 0 {
			cellW := (d.Rect.Width - float32(store.GridCols-1)*gridGap) / float32(store.GridCols)
			origin := gfx.Point{X: d.Rect.X, Y: d.Rect.Y}
			for row := range totalRows {
				for col := range store.GridCols {
					cell := m.grid.rectFor(origin, cellW, col, row, 1, 1)
					d.Canvas.RoundedBorder(cell, 6, 1, theme.Border, theme.Faint)
				}
			}
		}
	}).Children(func() {
		width := float32(1180)
		if measured > 0 {
			width = measured
		}
		cellW := (width - float32(store.GridCols-1)*gridGap) / float32(store.GridCols)
		stepX := cellW + gridGap
		stepY := gridRowUnit + gridGap

		for _, w := range items {
			v.Key(w.ID)
			x := float32(w.Col) * stepX
			y := float32(w.Row) * stepY
			cw := max(float32(w.ColSpan)*cellW+float32(w.ColSpan-1)*gridGap, 80)
			ch := max(float32(w.RowSpan)*gridRowUnit+float32(w.RowSpan-1)*gridGap, 80)
			m.widgetCardBox(w, x, y, cw, ch)
		}

		if m.customizeOpen {
			m.grid.View(m.Widgets, totalRows)
		}
	})
}

func hasWidget(items []store.Widget, id string) bool {
	for _, w := range items {
		if w.ID == id {
			return true
		}
	}
	return false
}

var widgetSettingsIcon = gfx.Icon{ViewBox: 24, Stroke: 1.75, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
	gfx.MoveTo(10.5, 4.8), gfx.LineTo(10.8, 2.0), gfx.LineTo(13.2, 2.0), gfx.LineTo(13.5, 4.8),
	gfx.LineTo(16.0, 5.9), gfx.LineTo(18.2, 4.1), gfx.LineTo(19.9, 5.8), gfx.LineTo(18.1, 8.0),
	gfx.LineTo(19.2, 10.5), gfx.LineTo(22.0, 10.8), gfx.LineTo(22.0, 13.2), gfx.LineTo(19.2, 13.5),
	gfx.LineTo(18.1, 16.0), gfx.LineTo(19.9, 18.2), gfx.LineTo(18.2, 19.9), gfx.LineTo(16.0, 18.1),
	gfx.LineTo(13.5, 19.2), gfx.LineTo(13.2, 22.0), gfx.LineTo(10.8, 22.0), gfx.LineTo(10.5, 19.2),
	gfx.LineTo(8.0, 18.1), gfx.LineTo(5.8, 19.9), gfx.LineTo(4.1, 18.2), gfx.LineTo(5.9, 16.0),
	gfx.LineTo(4.8, 13.5), gfx.LineTo(2.0, 13.2), gfx.LineTo(2.0, 10.8), gfx.LineTo(4.8, 10.5),
	gfx.LineTo(5.9, 8.0), gfx.LineTo(4.1, 5.8), gfx.LineTo(5.8, 4.1), gfx.LineTo(8.0, 5.9),
	gfx.ClosePath(),
	gfx.MoveTo(12, 9.0), gfx.QuadTo(15.0, 9.0, 15.0, 12), gfx.QuadTo(15.0, 15.0, 12, 15.0),
	gfx.QuadTo(9.0, 15.0, 9.0, 12), gfx.QuadTo(9.0, 9.0, 12, 9.0),
}}

func (m *model) widgetCardBox(w store.Widget, x, y, width, height float32) {
	ws := m.WidgetState(w.ID)
	card := v.Column().Size(width, height).Self(v.Start).MarginLeft(x).MarginTop(y).
		Background(theme.Faint).Radius(10).Pad(14).Gap(10).Clip()
	if m.customizeOpen {
		card = card.Border(1, theme.Border)
	}
	card.Children(func() {
		components.Row(func() {
			components.Title(w.Title)
			if w.Kind != store.WidgetWeekTime && ws.Total > 0 {
				components.Small(fmt.Sprintf("%d 项", ws.Total))
			}
			v.Spacer()
			if !m.customizeOpen {
				if w.Kind == store.WidgetAssigned {
					hasFilter := w.Sort != "" || len(w.Statuses) > 0
					isOpen := m.widgetSettingsOpen && m.widgetSettingsID == w.ID
					btnBg := theme.Faint
					btnHover := theme.Hover
					iconColor := theme.InkMuted
					if hasFilter || isOpen {
						btnBg = theme.Blue
						btnHover = theme.BlueHover
						iconColor = theme.Accent
					}
					setBtn := components.IconButton(components.IconButtonSpec{
						Label:     "设置 " + w.Title,
						Icon:      widgetSettingsIcon,
						Size:      26,
						IconSize:  14,
						Bg:        btnBg,
						HoverBg:   btnHover,
						PressBg:   theme.Press,
						Ink:       iconColor,
						Tooltip:   "排序与状态筛选",
						SkipFocus: true,
					})
					if setBtn.Clicked() {
						if isOpen {
							m.widgetSettingsOpen = false
						} else {
							m.widgetSettingsID = w.ID
							m.widgetSettingsOpen = true
						}
					}
					if m.widgetSettingsID == w.ID && m.widgetSettingsOpen {
						v.Popover(setBtn, &m.widgetSettingsOpen, v.PopoverSpec{
							Align:   v.End,
							Width:   288,
							Padding: 12,
							Offset:  4,
							Instant: true,
						}, func() {
							m.widgetSettingsContent(w)
						})
					}
				}
				refreshColor := theme.InkMuted
				if ws.Busy {
					refreshColor = theme.Border
				}
				refreshBtn := components.IconButton(components.IconButtonSpec{
					Label:     "刷新 " + w.Title,
					Icon:      detailRefreshIcon,
					Size:      26,
					IconSize:  14,
					Bg:        theme.Faint,
					HoverBg:   theme.Hover,
					PressBg:   theme.Press,
					Ink:       refreshColor,
					Tooltip:   "刷新",
					Disabled:  ws.Busy,
					SkipFocus: true,
				})
				if refreshBtn.Clicked() {
					m.RefreshWidget(w.ID)
				}
			}
		})
		if ws.Busy {
			components.Small("正在加载…")
			return
		}
		if ws.Err != "" {
			v.Wrap(ws.Err).FillWidth().Color(theme.Warn)
			return
		}
		if w.Kind == store.WidgetWeekTime {
			v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12).Gap(8).Children(func() {
				m.weekTimeBody(ws)
			})
			return
		}
		if len(ws.Rows) == 0 {
			components.Small("暂无待处理任务")
			return
		}
		layout := measureIssueRowLayout(ws.Rows)
		scroll := v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12).Gap(8)
		scroll.Children(func() {
			for _, row := range ws.Rows {
				v.Key(row.Key())
				v.MemoOn(makeIssueRowMemoKey(row, layout, theme.Dark), func() {
					m.issueCompactRow(row, layout)
				}).FillWidth()
			}
			if ws.LoadingMore {
				v.Row().FillWidth().Justify(v.Center).PadY(4).Children(func() {
					components.Small("正在加载更多…")
				})
			} else if ws.More {
				v.Row().FillWidth().Justify(v.Center).PadY(2).Children(func() {
					if components.Hand(components.LabelButton("加载更多", "加载更多 "+w.Title).Ghost().Height(24).PadX(10)).Clicked() {
						m.LoadMoreWidget(w.ID)
					}
				})
			}
		})
		if pst := scroll.ScrollState(); pst != nil && ws.More && !ws.Busy && !ws.LoadingMore {
			nearBottom := pst.Max() > 0 && pst.Offset >= pst.Max()-80
			notFilled := pst.Viewport > 0 && pst.Content > 0 && pst.Max() <= 1
			if nearBottom || notFilled {
				m.LoadMoreWidget(w.ID)
			}
		}
	})
}

func visibleFilterStatuses(statuses []r.Ref) []r.Ref {
	if len(statuses) > 6 {
		return statuses[:len(statuses)-6]
	}
	return statuses
}

func (m *model) widgetSettingsContent(w store.Widget) {
	type sortOpt struct {
		key   string
		label string
	}
	sortOpts := []sortOpt{
		{"", "最近更新"},
		{"status", "状态排序"},
		{"created_desc", "最近创建"},
		{"done_asc", "完成度 ↑"},
	}
	v.Column().FillWidth().Gap(10).Children(func() {
		v.Row().FillWidth().Items(v.Center).Children(func() {
			v.Text("排序方式").FontSize(12).Bold().Color(theme.InkMuted)
			v.Spacer()
			if w.Sort != "" || len(w.Statuses) > 0 {
				if components.Hand(components.LabelButton("重置默认", "重置待办筛选").Ghost().Height(22).PadX(6)).Clicked() {
					m.UpdateWidgetFilter(w.ID, "", nil)
				}
			}
		})
		for i := 0; i < len(sortOpts); i += 2 {
			v.Row().FillWidth().Gap(6).Children(func() {
				for j := range 2 {
					if i+j >= len(sortOpts) {
						return
					}
					opt := sortOpts[i+j]
					selected := w.Sort == opt.key
					bg := theme.Faint
					fg := theme.Text
					hoverBg := theme.Hover
					border := theme.Border
					if selected {
						bg = theme.Blue
						fg = theme.Accent
						hoverBg = theme.BlueHover
						border = theme.Accent
					}
					btn := components.Hoverable(
						v.ButtonBase("排序 "+opt.label).Basis(0).Grow(1).Height(28).Radius(6).Background(bg).Border(1, border),
						hoverBg, theme.Press,
					).Children(func() {
						v.Text(opt.label).FontSize(12).Color(fg)
					})
					if btn.Clicked() {
						m.UpdateWidgetFilter(w.ID, opt.key, w.Statuses)
					}
				}
			})
		}
		v.Divider()
		v.Column().FillWidth().Gap(6).Children(func() {
			components.Small("状态筛选（多选，不选则显示全部未关闭）")
			visibleStatuses := visibleFilterStatuses(m.Catalog.Statuses)
			if len(visibleStatuses) == 0 {
				components.Small("正在读取状态列表…")
				return
			}
			v.Flow().FillWidth().Gap(6).Children(func() {
				for _, st := range visibleStatuses {
					checked := slices.Contains(w.Statuses, st.ID)
					bg := theme.Faint
					fg := theme.Text
					border := theme.Border
					mark := "☐ "
					if checked {
						bg = theme.Blue
						fg = theme.Accent
						border = theme.Accent
						mark = "☑ "
					}
					btn := components.Hoverable(
						v.ButtonBase("筛选状态 "+st.Name).Height(26).PadX(8).Radius(6).Background(bg).Border(1, border),
						theme.BlueHover, theme.Press,
					).Children(func() {
						v.Text(mark + st.Name).FontSize(12).Color(fg)
					})
					if btn.Clicked() {
						var next []int
						if checked {
							for _, id := range w.Statuses {
								if id != st.ID {
									next = append(next, id)
								}
							}
						} else {
							next = append(slices.Clone(w.Statuses), st.ID)
						}
						m.UpdateWidgetFilter(w.ID, w.Sort, next)
					}
				}
			})
		})
	})
}

func (m *model) issueCompactRow(row r.Row, layout issueRowLayout) {
	m.issueRowCard(row, theme.White, layout)
}

func (m *model) weekTimeBody(ws *workbench.WidgetData) {
	if m.selectedTimeDay != "" && (m.selectedTimeDay < ws.WeekFrom || m.selectedTimeDay > ws.WeekTo) {
		m.selectedTimeDay = ""
		m.CloseTimeEntryEdit()
	}
	var total float64
	byDay := make(map[string]float64)
	for _, e := range ws.Entries {
		total += e.Hours
		byDay[e.SpentOn] += e.Hours
	}
	components.Row(func() {
		v.Text(fmt.Sprintf("%g h", total)).FontSize(22).Bold().Color(theme.Accent)
		components.Small(fmt.Sprintf("%s 至 %s · %d 条记录", ws.WeekFrom, ws.WeekTo, len(ws.Entries)))
		v.Spacer()
		if m.selectedTimeDay == "" {
			components.Small("点击周几查看明细")
		} else {
			components.Small("再点一次收起")
		}
	})
	weekdays := []string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}
	selectedTitle := m.selectedTimeDay
	if monday, err := time.Parse("2006-01-02", ws.WeekFrom); err == nil {
		v.Row().FillWidth().Gap(6).Children(func() {
			for i := range 7 {
				d := monday.AddDate(0, 0, i).Format("2006-01-02")
				h := byDay[d]
				selected := d == m.selectedTimeDay
				if selected {
					selectedTitle = fmt.Sprintf("%s（%s）", weekdays[i], d)
				}
				bg := theme.White
				hoverBg := theme.Blue
				if selected {
					bg = theme.Blue
					hoverBg = theme.BlueHover
				}
				tip := fmt.Sprintf("%s %s（%g h）", weekdays[i], d, h)
				btn := components.Hoverable(
					v.ButtonBase(weekdays[i]).Basis(0).Grow(1).Background(bg).Radius(6).Pad(6).Tooltip(tip),
					hoverBg, theme.BlueHover,
				).Children(func() {
					v.Column().FillWidth().Items(v.Center).Gap(2).Children(func() {
						if selected {
							v.Text(weekdays[i]).FontSize(12).Bold().Color(theme.Accent)
						} else {
							components.Small(weekdays[i])
						}
						if h == 0 {
							v.Text("—").FontSize(12).Muted()
						} else {
							v.Text(fmt.Sprintf("%g h", h)).FontSize(12).Bold().Color(theme.Accent)
						}
					})
				})
				if btn.Clicked() {
					if m.selectedTimeDay == d {
						m.selectedTimeDay = ""
					} else {
						m.selectedTimeDay = d
					}
					m.CloseTimeEntryEdit()
				}
			}
		})
	}
	if m.selectedTimeDay == "" {
		return
	}

	var dayEntries []r.TimeEntry
	for _, e := range ws.Entries {
		if e.SpentOn == m.selectedTimeDay {
			dayEntries = append(dayEntries, e)
		}
	}
	v.Divider()
	components.Row(func() {
		v.Text(selectedTitle).FontSize(13).Bold().Color(theme.Accent)
		v.Spacer()
		components.Small(fmt.Sprintf("%g h · %d 条", byDay[m.selectedTimeDay], len(dayEntries)))
	})
	if len(dayEntries) == 0 {
		components.Small("当天暂未登记工时")
		return
	}
	for _, e := range dayEntries {
		v.KeyInt(e.ID)
		editing := m.TimeEdit != nil && m.TimeEdit.Open && m.TimeEdit.EntryID == e.ID
		cardBorder := theme.Border
		if editing {
			cardBorder = theme.Accent
		}
		v.Column().FillWidth().Background(theme.White).Border(1, cardBorder).Radius(7).PadX(10).PadY(7).Gap(3).Children(func() {
			// 第一行：工时 + 活动标签 + 工单标题/项目 + 编辑图标按钮
			v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
				v.Text(fmt.Sprintf("%g h", e.Hours)).FontSize(13).Bold().Color(theme.Accent).Shrink(0)
				if e.Activity.Name != "" {
					v.Text(e.Activity.Name).FontSize(11).Color(theme.InkMuted).Background(theme.Faint).Radius(4).PadX(5).PadY(1).Shrink(0)
				}
				if e.IssueID > 0 {
					title := e.Subject
					if title == "" {
						title = fmt.Sprintf("工单 #%d", e.IssueID)
					}
					label := fmt.Sprintf("#%d %s", e.IssueID, title)
					linkBtn := components.Hoverable(
						v.ButtonBase(label).Basis(0).Grow(1).Height(22).PadX(4).Radius(4).Background(theme.White).Tooltip(label),
						theme.Blue, theme.BlueHover,
					).Children(func() {
						v.Row().Fill().Items(v.Center).Children(func() {
							v.Text(label).FontSize(12).Bold().Color(theme.Text).Ellipsis().Basis(0).Grow(1)
						})
					})
					if linkBtn.Clicked() {
						m.OpenRow(r.Row{ID: e.IssueID, Title: e.Subject, Project: e.Project.Name}, false)
					}
				} else {
					v.Text(value(e.Project.Name)).FontSize(12).Bold().Color(theme.Text).Ellipsis().Basis(0).Grow(1)
				}
				editBg := theme.White
				editHover := theme.Hover
				editIconColor := theme.InkMuted
				if editing {
					editBg = theme.Blue
					editHover = theme.BlueHover
					editIconColor = theme.Accent
				}
				editBtn := components.IconButton(components.IconButtonSpec{
					Label:     fmt.Sprintf("编辑工时 %d", e.ID),
					Icon:      detailEditIcon,
					Size:      24,
					IconSize:  13,
					Radius:    5,
					Bg:        editBg,
					HoverBg:   editHover,
					PressBg:   theme.Press,
					Ink:       editIconColor,
					Tooltip:   "编辑工时",
					SkipFocus: true,
				})
				if editBtn.Clicked() {
					if editing {
						m.CloseTimeEntryEdit()
					} else {
						m.OpenTimeEntryEdit(e)
					}
				}
			})
			// 第二行：项目/备注单行摘要 + 日期
			var summary string
			if e.IssueID > 0 {
				summary = nonemptyJoin(" · ", e.Project.Name, strings.TrimSpace(e.Comments))
			} else {
				summary = strings.TrimSpace(e.Comments)
			}
			if summary == "" {
				summary = "无备注"
			}
			v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
				v.Text(summary).FontSize(12).Muted().Ellipsis().Basis(0).Grow(1)
				v.Text(e.SpentOn).FontSize(11).Muted().Shrink(0)
			})
		})
		if editing {
			m.weekTimeEditPanel(e.ID)
		}
	}
}

func (m *model) weekTimeEditPanel(entryID int) {
	ed := m.TimeEdit
	if ed == nil || !ed.Open || ed.EntryID != entryID {
		return
	}
	if ed.ActivityID == 0 && len(m.Catalog.Activities) > 0 {
		ed.ActivityID = m.Catalog.Activities[0].ID
	}
	v.Column().FillWidth().Background(theme.Faint).Border(1, theme.Accent).Radius(7).Pad(10).Gap(8).Children(func() {
		v.Row().FillWidth().Gap(8).Items(v.End).Children(func() {
			v.Column().Width(88).Shrink(0).Gap(3).Children(func() {
				components.Small("耗时")
				v.TextField(&ed.Hours, "编辑工时耗时", "1.5 或 1:30").FillWidth()
			})
			v.Column().Width(142).Shrink(0).Gap(3).Children(func() {
				components.Small("日期")
				m.datePicker(fmt.Sprintf("weektime-edit:%d", entryID), "编辑工时日期", &ed.SpentOn, "选择日期", false, false)
			})
			v.Column().Basis(0).Grow(1).Gap(3).Children(func() {
				components.Small("活动")
				selectRef("编辑工时活动", &ed.ActivityID, m.Catalog.Activities, false, "选择活动", len(m.Catalog.Activities) == 0)
			})
		})
		if strings.TrimSpace(ed.Hours) != "" {
			if hrs, err := workbench.ParseHours(ed.Hours); err == nil {
				v.Text(fmt.Sprintf("= %.2g h", hrs)).FontSize(12).Bold().Color(theme.Success)
			} else {
				v.Text(err.Error()).FontSize(12).Color(theme.Warn)
			}
		}
		v.Column().FillWidth().Gap(3).Children(func() {
			components.Small("备注")
			tf := v.TextField(&ed.Comments, "编辑工时备注", "填写工作内容说明").FillWidth()
			if tf.Submitted() {
				m.SubmitTimeEntryEdit()
			}
		})
		if ed.Err != "" {
			v.Wrap(ed.Err).FillWidth().FontSize(12).Color(theme.Warn)
		}
		components.Row(func() {
			v.Spacer()
			if components.Hand(components.LabelButton("取消", "取消编辑工时").Outline().Height(26).PadX(10).Disabled(ed.Submitting)).Clicked() {
				m.CloseTimeEntryEdit()
			}
			saveTxt := "保存"
			if ed.Submitting {
				saveTxt = "保存中…"
			}
			if components.Hand(components.LabelButton(saveTxt, "保存工时").Primary().Height(26).PadX(12).Disabled(ed.Submitting)).Clicked() {
				m.SubmitTimeEntryEdit()
			}
		})
	})
}

func nonemptyJoin(sep string, ss ...string) string {
	return strings.Join(nonempty(ss...), sep)
}
