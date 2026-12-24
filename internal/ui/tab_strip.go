package ui

import (
	"math"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

const (
	tabStripHeight = float32(34)
	tabPadX        = float32(10)
	tabGap         = float32(6)
	tabCloseSize   = float32(16)
	tabMaxWidth    = float32(220)
	tabMinWidth    = float32(84)
)

type tabStripAction uint8

const (
	tabActionNone tabStripAction = iota
	tabActionActivate
	tabActionClose
	tabActionContext
	tabActionMove
)

type tabStripEvent struct {
	kind   tabStripAction
	key    string
	target int
	rect   gfx.Rect
}

type tabWidthKey struct {
	title     string
	fixedIcon bool
	fontSize  float32
}

type tabStrip struct {
	tabs       []*workbench.Tab
	activeKey  string
	seenKey    string
	revealKey  string
	offset     float32
	maxOffset  float32
	width      float32
	rects      []gfx.Rect
	pending    tabStripEvent
	widthCache map[tabWidthKey]float32

	pressKey    string
	pressX      float32
	pressOffset float32
	dragging    bool
	dragX       float32

	handlers v.Handlers
	drawFn   func(*v.DrawContext)
	prepared bool
}

func newTabStrip() *tabStrip {
	return &tabStrip{}
}

func (s *tabStrip) prepare() {
	if s.prepared {
		return
	}
	s.prepared = true
	s.handlers.Pointer = s.pointer
	s.handlers.Scroll = s.scroll
	s.drawFn = s.draw
}

func (s *tabStrip) View(tabs []*workbench.Tab, activeKey string) v.Box {
	s.prepare()
	s.tabs = append(s.tabs[:0], tabs...)
	s.activeKey = activeKey
	if activeKey != s.seenKey {
		s.seenKey = activeKey
		s.revealKey = activeKey
	}
	return v.Control("标签页栏", &s.handlers).Height(tabStripHeight).Basis(0).Grow(1).
		EllipsisTooltip(true).EllipsisTooltipOn(v.TooltipBottom).Draw(s.drawFn)
}

func (s *tabStrip) takeEvent() tabStripEvent {
	ev := s.pending
	s.pending = tabStripEvent{}
	return ev
}

func (s *tabStrip) tabWidth(canvas *gfx.Canvas, t *v.Theme, tab *workbench.Tab) float32 {
	title := tab.Title
	if title == "" {
		title = tab.Key
	}
	fixedIcon := tab.Permanent() || tab.Pinned
	key := tabWidthKey{title: title, fixedIcon: fixedIcon, fontSize: t.Metrics.FontSizeM}
	if s.widthCache != nil {
		if cached, ok := s.widthCache[key]; ok {
			return cached
		}
	}
	w := canvas.TextWidthWeight(title, t.Metrics.FontSizeM, gfx.WeightSemibold) + 2*tabPadX + 4
	if fixedIcon {
		w += 14 + tabGap
	} else {
		w += tabCloseSize + tabGap/2
	}
	w = min(max(w, tabMinWidth), tabMaxWidth)
	res := float32(math.Ceil(float64(w)))
	if s.widthCache == nil {
		s.widthCache = make(map[tabWidthKey]float32, 16)
	} else if len(s.widthCache) >= 128 {
		clear(s.widthCache)
	}
	s.widthCache[key] = res
	return res
}

func (s *tabStrip) overflow() bool {
	return s.maxOffset > 1
}

func (s *tabStrip) canScrollLeft() bool {
	return s.offset > 1
}

func (s *tabStrip) canScrollRight() bool {
	return s.maxOffset > 1 && s.offset < s.maxOffset-1
}

func (s *tabStrip) scrollBy(delta float32) {
	if s.maxOffset <= 0 {
		s.offset = 0
		return
	}
	s.offset = float32(math.Round(float64(min(max(s.offset+delta, 0), s.maxOffset))))
}

func (s *tabStrip) layoutSplit(canvas *gfx.Canvas, t *v.Theme, origin gfx.Rect, fn func(i int, r gfx.Rect)) (permW, restW float32) {
	permEnd := 0
	for permEnd < len(s.tabs) && s.tabs[permEnd].Permanent() {
		permEnd++
	}
	for i := range permEnd {
		w := s.tabWidth(canvas, t, s.tabs[i])
		if fn != nil {
			fn(i, gfx.Rect{X: origin.X + permW, Y: origin.Y + 2, Width: w - 4, Height: origin.Height - 4})
		}
		permW += w
	}
	for i := permEnd; i < len(s.tabs); i++ {
		w := s.tabWidth(canvas, t, s.tabs[i])
		if fn != nil {
			fn(i, gfx.Rect{X: origin.X + permW + restW - s.offset, Y: origin.Y + 2, Width: w - 4, Height: origin.Height - 4})
		}
		restW += w
	}
	return permW, restW
}

func (s *tabStrip) scroll(event gfx.ScrollEvent) gfx.EventResult {
	delta := event.DeltaX
	if math.Abs(float64(event.DeltaY)) > math.Abs(float64(event.DeltaX)) {
		delta = event.DeltaY
	}
	if delta == 0 || s.maxOffset <= 0 {
		return gfx.EventResult{}
	}
	before := s.offset
	// 向下滚轮（DeltaY > 0）向右滚动（offset 增大）
	s.offset = min(max(s.offset+delta, 0), s.maxOffset)
	return gfx.EventResult{Handled: s.offset != before, Repaint: s.offset != before}
}

func (s *tabStrip) tabIndexByKey(key string) int {
	for i, t := range s.tabs {
		if t.Key == key {
			return i
		}
	}
	return -1
}

func (s *tabStrip) moveBounds(idx int) (low, high int) {
	permEnd := 0
	for permEnd < len(s.tabs) && s.tabs[permEnd].Permanent() {
		permEnd++
	}
	pinnedEnd := permEnd
	for pinnedEnd < len(s.tabs) && s.tabs[pinnedEnd].Pinned {
		pinnedEnd++
	}
	if s.tabs[idx].Pinned {
		return permEnd, pinnedEnd - 1
	}
	return pinnedEnd, len(s.tabs) - 1
}

func (s *tabStrip) pointer(event gfx.PointerEvent) gfx.EventResult {
	parts := s.handlers.Parts()
	part, on := event.Target.In(parts)
	switch event.Kind {
	case gfx.PointerMove:
		if s.pressKey != "" {
			if !s.dragging && math.Abs(float64(event.X-s.pressX)) >= 4 {
				s.dragging = true
			}
			if s.dragging {
				s.dragX = event.X
				cur := s.tabIndexByKey(s.pressKey)
				if cur >= 0 && !s.tabs[cur].Permanent() && cur < len(s.rects) {
					low, high := s.moveBounds(cur)
					target := cur
					for i := low; i <= high && i < len(s.rects); i++ {
						mid := s.rects[i].X + s.rects[i].Width/2
						if i < cur && event.X < mid {
							target = i
							break
						}
						if i > cur && event.X > mid {
							target = i
						}
					}
					if target != cur {
						s.pending = tabStripEvent{kind: tabActionMove, key: s.pressKey, target: target}
					}
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		return gfx.EventResult{}
	case gfx.PointerUp:
		if s.pressKey != "" {
			wasDrag := s.dragging
			s.pressKey = ""
			s.dragging = false
			if wasDrag {
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
	case gfx.PointerDown:
		if !on {
			return gfx.EventResult{}
		}
		i := part / 2
		if i < 0 || i >= len(s.tabs) {
			return gfx.EventResult{}
		}
		tab := s.tabs[i]
		if part%2 == 1 {
			if event.Button == gfx.PointerButtonPrimary && !tab.Pinned && !tab.Permanent() {
				s.pending = tabStripEvent{kind: tabActionClose, key: tab.Key}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		}
		switch event.Button {
		case gfx.PointerButtonPrimary:
			s.revealKey = tab.Key
			if !tab.Permanent() {
				s.pressKey = tab.Key
				s.pressX = event.X
				s.dragX = event.X
				if i < len(s.rects) {
					s.pressOffset = event.X - s.rects[i].X
				} else {
					s.pressOffset = 0
				}
				s.dragging = false
			}
			s.pending = tabStripEvent{kind: tabActionActivate, key: tab.Key}
			return gfx.EventResult{Handled: true, Repaint: true, Focus: parts.At(2 * i)}
		case gfx.PointerButtonMiddle:
			if !tab.Pinned && !tab.Permanent() {
				s.pending = tabStripEvent{kind: tabActionClose, key: tab.Key}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		case gfx.PointerButtonSecondary:
			var r gfx.Rect
			if i < len(s.rects) {
				r = s.rects[i]
			}
			s.pending = tabStripEvent{kind: tabActionContext, key: tab.Key, rect: r}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	return gfx.EventResult{}
}

func (s *tabStrip) draw(d *v.DrawContext) {
	canvas, th := d.Canvas, d.Theme
	parts := s.handlers.Parts()
	s.width = d.Rect.Width
	permW, restW := s.layoutSplit(canvas, th, d.Rect, nil)
	restViewport := max(s.width-permW, 0)
	s.maxOffset = max(restW-restViewport, 0)
	if s.revealKey != "" {
		var left, right float32
		foundRest := false
		x := float32(0)
		for _, tab := range s.tabs {
			if tab.Permanent() {
				continue
			}
			w := s.tabWidth(canvas, th, tab)
			if tab.Key == s.revealKey {
				left, right = x, x+w
				foundRest = true
				break
			}
			x += w
		}
		if foundRest {
			switch {
			case left < s.offset:
				s.offset = left
			case right > s.offset+restViewport:
				s.offset = right - restViewport
			}
		}
		s.revealKey = ""
	}
	s.offset = float32(math.Round(float64(min(max(s.offset, 0), s.maxOffset))))
	s.rects = s.rects[:0]

	endX := d.Rect.X
	size := th.Metrics.FontSizeM
	var dragTab *workbench.Tab
	dragIdx := -1
	var dragSlotRect gfx.Rect

	drawTabBody := func(tab *workbench.Tab, r gfx.Rect, ink gfx.Color, weight float32, closeBg gfx.Color) bool {
		x := r.X + tabPadX
		switch {
		case tab.Permanent():
			canvas.DrawIcon(tabHomeIcon, gfx.Rect{X: x, Y: r.Y + (r.Height-14)/2, Width: 14, Height: 14}, ink)
			x += 14 + tabGap
		case tab.Pinned:
			canvas.DrawIcon(tabPinIcon, gfx.Rect{X: x, Y: r.Y + (r.Height-13)/2, Width: 13, Height: 13}, theme.Accent)
			x += 13 + tabGap
		}
		labelW := r.Width - (x - r.X) - tabPadX
		if !tab.Permanent() && !tab.Pinned {
			labelW -= tabCloseSize + tabGap/2
		}
		title := tab.Title
		if title == "" {
			title = tab.Key
		}
		shown := canvas.FitLine(title, size, weight, max(labelW, 0))
		canvas.Label(shown, gfx.Rect{X: x, Y: r.Y, Width: max(labelW, 0), Height: r.Height}, gfx.TextStyle{
			Size: size, Weight: weight, Color: ink,
		})
		if !tab.Permanent() && !tab.Pinned {
			btn := gfx.Rect{
				X:      r.X + r.Width - tabPadX/2 - tabCloseSize,
				Y:      r.Y + (r.Height-tabCloseSize)/2,
				Width:  tabCloseSize,
				Height: tabCloseSize,
			}
			canvas.Rounded(btn, 4, closeBg)
			canvas.DrawIcon(tabCloseIcon, gfx.Rect{X: btn.X + 3, Y: btn.Y + 3, Width: tabCloseSize - 6, Height: tabCloseSize - 6}, ink)
		}
		return shown != title
	}

	hoverPart := -1
	if p, ok := canvas.Hovered().In(parts); ok {
		hoverPart = p
	}

	drawOneTab := func(i int, r gfx.Rect) {
		tab := s.tabs[i]
		s.rects = append(s.rects, r)
		endX = max(endX, r.X+r.Width+4)
		selected := tab.Key == s.activeKey
		hovered := hoverPart == 2*i || hoverPart == 2*i+1
		draggingThis := s.dragging && s.pressKey == tab.Key
		if !draggingThis && (r.X+r.Width < d.Rect.X || r.X > d.Rect.X+d.Rect.Width) {
			return
		}
		title := tab.Title
		if title == "" {
			title = tab.Key
		}

		if draggingThis {
			dragTab = tab
			dragIdx = i
			dragSlotRect = r
			canvas.RoundedBorder(r, 7, 1, theme.AccentSoft, theme.Blue)
			canvas.HitWithOptions(parts.At(2*i), r, title, gfx.HitOptions{
				Role:     gfx.RoleTab,
				Selected: selected,
				Cursor:   gfx.PointerCursorGrabbing,
			})
			return
		}

		tabBg := theme.Faint
		if selected {
			tabBg = theme.White
			canvas.Rounded(r, 7, tabBg)
			canvas.RoundedBorder(r, 7, 1, th.Border, gfx.Color{})
		} else {
			if hovered {
				tabBg = theme.Blue
			}
			canvas.Rounded(r, 7, tabBg)
		}
		closeBg := tabBg
		if hoverPart == 2*i+1 {
			closeBg = th.Hover
		}

		ink := th.MutedForeground
		if selected {
			ink = theme.Accent
		}
		weight := gfx.WeightMedium
		if selected {
			weight = gfx.WeightSemibold
		}
		truncated := drawTabBody(tab, r, ink, weight, closeBg)

		canvas.HitWithOptions(parts.At(2*i), r, title, gfx.HitOptions{
			Role:     gfx.RoleTab,
			Selected: selected,
		})
		if truncated {
			canvas.HoverHint(0, r, title, parts.At(2*i))
		}

		if !tab.Permanent() && !tab.Pinned {
			btn := gfx.Rect{
				X:      r.X + r.Width - tabPadX/2 - tabCloseSize,
				Y:      r.Y + (r.Height-tabCloseSize)/2,
				Width:  tabCloseSize,
				Height: tabCloseSize,
			}
			canvas.HitWithOptions(parts.At(2*i+1), btn, "关闭 "+title, gfx.HitOptions{
				Role:        gfx.RoleButton,
				Description: title,
				SkipTab:     true,
				SkipFocus:   true,
			})
		}
	}

	// 先在右侧裁剪区绘制可滚动标签，再在最左固定绘制永久标签（我的工作台）
	restClip := gfx.Rect{X: d.Rect.X + permW, Y: d.Rect.Y, Width: restViewport, Height: d.Rect.Height}
	var permItems []struct {
		i int
		r gfx.Rect
	}
	var restItems []struct {
		i int
		r gfx.Rect
	}
	s.layoutSplit(canvas, th, d.Rect, func(i int, r gfx.Rect) {
		if s.tabs[i].Permanent() {
			permItems = append(permItems, struct {
				i int
				r gfx.Rect
			}{i, r})
		} else {
			restItems = append(restItems, struct {
				i int
				r gfx.Rect
			}{i, r})
		}
	})
	s.rects = make([]gfx.Rect, len(s.tabs))
	drawTab := func(i int, r gfx.Rect) {
		prev := len(s.rects)
		_ = prev
		saved := s.rects
		tmp := make([]gfx.Rect, 0, 1)
		s.rects = tmp
		drawOneTab(i, r)
		saved[i] = r
		s.rects = saved
	}

	canvas.Clip(d.Rect)
	for _, it := range permItems {
		drawTab(it.i, it.r)
	}
	canvas.Unclip()

	canvas.Clip(restClip)
	for _, it := range restItems {
		drawTab(it.i, it.r)
	}
	if dragTab != nil && dragIdx >= 0 && len(s.rects) == len(s.tabs) {
		low, high := s.moveBounds(dragIdx)
		minX := s.rects[low].X
		maxX := max(s.rects[high].X+s.rects[high].Width-dragSlotRect.Width, minX)
		floatX := min(max(s.dragX-s.pressOffset, minX), maxX)
		floatRect := gfx.Rect{X: floatX, Y: dragSlotRect.Y - 1, Width: dragSlotRect.Width, Height: dragSlotRect.Height}
		shadow := gfx.Rect{X: floatRect.X, Y: floatRect.Y + 2, Width: floatRect.Width, Height: floatRect.Height}
		canvas.Rounded(shadow, 7, theme.Shadow)
		canvas.RoundedBorder(floatRect, 7, 1.5, theme.Accent, theme.White)
		drawTabBody(dragTab, floatRect, theme.Accent, gfx.WeightSemibold, theme.White)
	}
	canvas.Unclip()

	if right := d.Rect.X + d.Rect.Width; endX < right {
		canvas.MoveRegion(gfx.Rect{X: endX, Y: d.Rect.Y, Width: right - endX, Height: d.Rect.Height})
	}
}
