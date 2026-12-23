package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/linkrouter"
	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

var (
	tabCloseIcon = gfx.Icon{ViewBox: 24, Stroke: 2.5, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(18, 6), gfx.LineTo(6, 18), gfx.MoveTo(6, 6), gfx.LineTo(18, 18),
	}}
	tabPinIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 17), gfx.LineTo(12, 22),
		gfx.MoveTo(9, 4), gfx.LineTo(15, 4),
		gfx.LineTo(14, 10), gfx.LineTo(17, 13),
		gfx.LineTo(7, 13), gfx.LineTo(10, 10), gfx.ClosePath(),
	}}
	tabHomeIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(3, 10.5), gfx.LineTo(12, 3), gfx.LineTo(21, 10.5),
		gfx.MoveTo(5.5, 9.5), gfx.LineTo(5.5, 20), gfx.LineTo(18.5, 20), gfx.LineTo(18.5, 9.5),
		gfx.MoveTo(9.5, 20), gfx.LineTo(9.5, 14), gfx.LineTo(14.5, 14), gfx.LineTo(14.5, 20),
	}}
	titleSearchIcon = gfx.Icon{ViewBox: 24, Stroke: 2.2, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(10.5, 4), gfx.LineTo(15.1, 5.9), gfx.LineTo(17, 10.5),
		gfx.LineTo(15.1, 15.1), gfx.LineTo(10.5, 17), gfx.LineTo(5.9, 15.1),
		gfx.LineTo(4, 10.5), gfx.LineTo(5.9, 5.9), gfx.ClosePath(),
		gfx.MoveTo(15.2, 15.2), gfx.LineTo(20, 20),
	}}
	titleHistoryIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(4, 12), gfx.LineTo(6.3, 7), gfx.LineTo(12, 5), gfx.LineTo(17.1, 7.1),
		gfx.LineTo(19, 12), gfx.LineTo(17.1, 16.9), gfx.LineTo(12, 19), gfx.LineTo(5.5, 16),
		gfx.MoveTo(3.5, 7.5), gfx.LineTo(4, 12), gfx.LineTo(8.5, 11),
		gfx.MoveTo(12, 8.5), gfx.LineTo(12, 12.5), gfx.LineTo(15, 14.5),
	}}
	titlePlusIcon = gfx.Icon{ViewBox: 24, Stroke: 2.3, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 5), gfx.LineTo(12, 19),
		gfx.MoveTo(5, 12), gfx.LineTo(19, 12),
	}}
	titleChevronDownIcon = gfx.Icon{ViewBox: 24, Stroke: 2.3, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(6, 9), gfx.LineTo(12, 15), gfx.LineTo(18, 9),
	}}
	titleChevronLeftIcon = gfx.Icon{ViewBox: 24, Stroke: 2.3, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(15, 6), gfx.LineTo(9, 12), gfx.LineTo(15, 18),
	}}
	titleChevronRightIcon = gfx.Icon{ViewBox: 24, Stroke: 2.3, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(9, 6), gfx.LineTo(15, 12), gfx.LineTo(9, 18),
	}}
	titleGitHubIcon = gfx.Icon{ViewBox: 24, Stroke: 1.9, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 3), gfx.LineTo(18.4, 5.6), gfx.LineTo(21, 12),
		gfx.LineTo(18.4, 18.4), gfx.LineTo(12, 21), gfx.LineTo(5.6, 18.4),
		gfx.LineTo(3, 12), gfx.LineTo(5.6, 5.6), gfx.ClosePath(),
		gfx.MoveTo(9.5, 20.4), gfx.LineTo(9.5, 16), gfx.LineTo(10.5, 15),
		gfx.LineTo(7.8, 13.8), gfx.LineTo(7.5, 10.6), gfx.LineTo(8.5, 7.0),
		gfx.LineTo(10.5, 8.0), gfx.LineTo(13.5, 8.0), gfx.LineTo(15.5, 7.0),
		gfx.LineTo(16.5, 10.6), gfx.LineTo(16.2, 13.8), gfx.LineTo(13.5, 15),
		gfx.LineTo(14.5, 16), gfx.LineTo(14.5, 20.4),
		gfx.MoveTo(9.5, 17.6), gfx.LineTo(6.6, 16.8),
	}}
	logoCheckIcon = gfx.Icon{ViewBox: 128, Stroke: 11, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(47, 64), gfx.LineTo(59, 76), gfx.LineTo(82, 51),
	}}
	titleUpdateIcon = gfx.Icon{ViewBox: 24, Stroke: 2.3, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 4), gfx.LineTo(12, 15),
		gfx.MoveTo(7.5, 10.5), gfx.LineTo(12, 15), gfx.LineTo(16.5, 10.5),
		gfx.MoveTo(5, 19), gfx.LineTo(19, 19),
	}}
	titleMoonIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(19.5, 14.2), gfx.LineTo(15.6, 13.8), gfx.LineTo(12.2, 11.4),
		gfx.LineTo(10.6, 8.0), gfx.LineTo(10.8, 4.5), gfx.LineTo(6.4, 7.2),
		gfx.LineTo(4.5, 12), gfx.LineTo(6.7, 17.3), gfx.LineTo(12, 19.5),
		gfx.LineTo(16.8, 17.7), gfx.ClosePath(),
	}}
	titleSunIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 8), gfx.LineTo(14.8, 9.2), gfx.LineTo(16, 12),
		gfx.LineTo(14.8, 14.8), gfx.LineTo(12, 16), gfx.LineTo(9.2, 14.8),
		gfx.LineTo(8, 12), gfx.LineTo(9.2, 9.2), gfx.ClosePath(),
		gfx.MoveTo(12, 2.5), gfx.LineTo(12, 4.8),
		gfx.MoveTo(12, 19.2), gfx.LineTo(12, 21.5),
		gfx.MoveTo(2.5, 12), gfx.LineTo(4.8, 12),
		gfx.MoveTo(19.2, 12), gfx.LineTo(21.5, 12),
		gfx.MoveTo(5.3, 5.3), gfx.LineTo(6.9, 6.9),
		gfx.MoveTo(17.1, 17.1), gfx.LineTo(18.7, 18.7),
		gfx.MoveTo(18.7, 5.3), gfx.LineTo(17.1, 6.9),
		gfx.MoveTo(6.9, 17.1), gfx.LineTo(5.3, 18.7),
	}}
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

func parseQuickJump(raw string) (id, note int, ok bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, 0, false
	}
	s = strings.TrimLeft(s, "#")
	numPart := s
	if hash := strings.IndexByte(s, '#'); hash >= 0 {
		numPart = s[:hash]
		frag := strings.ToLower(strings.TrimSpace(s[hash+1:]))
		if strings.HasPrefix(frag, "note-") {
			if n, err := strconv.Atoi(strings.TrimPrefix(frag, "note-")); err == nil && n > 0 {
				note = n
			}
		}
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(numPart))
	if err != nil || parsed <= 0 {
		return 0, 0, false
	}
	return parsed, note, true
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

func userInitials(name string) string {
	s := strings.TrimSpace(name)
	if s == "" {
		return "?"
	}
	// 优先提取最后一段连续中文字符的首字（如 "TEAM-A 张明" -> "张"，"林舟" -> "林"）
	var lastRunes []rune
	var cur []rune
	for _, ch := range s {
		if unicode.Is(unicode.Han, ch) {
			cur = append(cur, ch)
		} else if len(cur) > 0 {
			lastRunes = cur
			cur = nil
		}
	}
	if len(cur) > 0 {
		lastRunes = cur
	}
	if len(lastRunes) > 0 {
		return string(lastRunes[0])
	}
	r, _ := utf8.DecodeRuneInString(s)
	if r <= unicode.MaxASCII && unicode.IsLetter(r) {
		return string(unicode.ToUpper(r))
	}
	for _, ch := range s {
		if unicode.IsLetter(ch) {
			return string(unicode.ToUpper(ch))
		}
	}
	return string(r)
}

func cropCircleBitmap(src gfx.Bitmap) (gfx.Bitmap, bool) {
	w, h := src.Width, src.Height
	side := min(w, h)
	if side <= 0 || len(src.Pix) < w*h*4 {
		return gfx.Bitmap{}, false
	}
	ox := (w - side) / 2
	oy := (h - side) / 2
	stride := src.Stride
	if stride <= 0 {
		stride = w * 4
	}
	dstPix := make([]byte, side*side*4)
	r := float64(side) / 2
	for y := range side {
		for x := range side {
			dx := float64(x) + 0.5 - r
			dy := float64(y) + 0.5 - r
			dist := math.Hypot(dx, dy)
			if dist > r+0.5 {
				continue
			}
			si := (oy+y)*stride + (ox+x)*4
			di := (y*side + x) * 4
			b, g, red, a := src.Pix[si], src.Pix[si+1], src.Pix[si+2], src.Pix[si+3]
			if dist > r-0.5 {
				fade := math.Max(0, math.Min(1, r+0.5-dist))
				a = uint8(float64(a) * fade)
			}
			dstPix[di], dstPix[di+1], dstPix[di+2], dstPix[di+3] = b, g, red, a
		}
	}
	return gfx.Bitmap{
		Width:  side,
		Height: side,
		Stride: side * 4,
		Pix:    dstPix,
	}, true
}

func (m *model) currentAvatarBitmap() (gfx.Bitmap, bool) {
	if len(m.UserAvatar) == 0 || m.UserAvatarVer == 0 {
		return gfx.Bitmap{}, false
	}
	if m.avatarVer != m.UserAvatarVer {
		m.avatarVer = m.UserAvatarVer
		m.avatarBitmap = gfx.Bitmap{}
		if bm, err := decodePicture(m.UserAvatar); err == nil && bm.Width > 0 && bm.Height > 0 {
			if circled, ok := cropCircleBitmap(bm); ok {
				m.localBitmapSeq++
				circled.ID = (1 << 60) | m.localBitmapSeq
				circled.Version = 1
				m.avatarBitmap = circled
			}
		}
	}
	return m.avatarBitmap, m.avatarBitmap.Width > 0
}

func drawAppLogo(d *v.DrawContext) {
	r := d.Rect
	d.Canvas.FillGradient(r, r.Width*0.24, 140, []gfx.GradientStop{
		gfx.Stop(0, gfx.RGB(255, 99, 86)),
		gfx.Stop(1, gfx.RGB(191, 21, 59)),
	})
	padX := r.Width * 0.21
	padY := r.Height * 0.19
	card := gfx.Rect{
		X:      r.X + padX,
		Y:      r.Y + padY,
		Width:  r.Width - 2*padX,
		Height: r.Height - 2*padY,
	}
	d.Canvas.Rounded(card, r.Width*0.09, theme.White)
	d.Canvas.DrawIcon(logoCheckIcon, r, gfx.RGB(218, 37, 67))
}

func pointInRectPad(p gfx.Point, r gfx.Rect, pad float32) bool {
	return r.Width > 0 && r.Height > 0 &&
		p.X >= r.X-pad && p.X <= r.X+r.Width+pad &&
		p.Y >= r.Y-pad && p.Y <= r.Y+r.Height+pad
}

func pointInQuickJumpCorridor(p gfx.Point, anchor, panel gfx.Rect) bool {
	if pointInRectPad(p, anchor, 2) || pointInRectPad(p, panel, 2) {
		return true
	}
	if anchor.Width <= 0 || panel.Width <= 0 {
		return false
	}
	bridgeLeft := anchor.X - 4
	bridgeRight := anchor.X + anchor.Width + 4
	bridgeTop := anchor.Y + anchor.Height - 2
	bridgeBottom := panel.Y + 4
	return bridgeBottom > bridgeTop &&
		p.X >= bridgeLeft && p.X <= bridgeRight &&
		p.Y >= bridgeTop && p.Y <= bridgeBottom
}

type quickJumpTrigger struct {
	handlers         v.Handlers
	drawFn           func(*v.DrawContext)
	prepared         bool
	nodeID           gfx.ID
	rect             gfx.Rect
	anchorOut        *gfx.Rect
	dismissedOut     *bool
	active           bool
	canHoverOpen     bool
	pressed          bool
	hoverOpenPending bool
	clickPending     bool
}

func newQuickJumpTrigger() *quickJumpTrigger {
	return &quickJumpTrigger{}
}

func (t *quickJumpTrigger) prepare() {
	if t.prepared {
		return
	}
	t.prepared = true
	t.handlers.Role = gfx.RoleButton
	t.handlers.Pointer = t.pointer
	t.drawFn = t.draw
}

func (t *quickJumpTrigger) pointer(event gfx.PointerEvent) gfx.EventResult {
	switch event.Kind {
	case gfx.PointerMove:
		if !t.pressed && t.canHoverOpen {
			t.hoverOpenPending = true
			return gfx.EventResult{Repaint: true}
		}
		return gfx.EventResult{}
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary {
			return gfx.EventResult{}
		}
		t.pressed = true
		t.hoverOpenPending = false
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.PointerUp:
		if event.Button != gfx.PointerButtonPrimary || !t.pressed {
			return gfx.EventResult{}
		}
		t.pressed = false
		if pointInRectPad(gfx.Point{X: event.X, Y: event.Y}, t.rect, 0) {
			t.clickPending = true
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.PointerExit:
		if !t.pressed {
			return gfx.EventResult{}
		}
		t.pressed = false
		return gfx.EventResult{Repaint: true}
	}
	return gfx.EventResult{}
}

func (t *quickJumpTrigger) draw(d *v.DrawContext) {
	t.nodeID = d.Node.ID
	t.rect = d.Rect
	if t.anchorOut != nil {
		*t.anchorOut = d.Rect
	}
	hovered := d.Canvas.Hovered() == d.Node.ID
	pressed := t.pressed || d.Canvas.Pressed() == d.Node.ID
	if t.dismissedOut != nil && *t.dismissedOut && !hovered {
		*t.dismissedOut = false
	}
	bg := theme.Faint
	ink := theme.InkMuted
	if t.active {
		bg = theme.Blue
		ink = theme.Accent
		if pressed {
			bg = theme.Press
		} else if hovered {
			bg = theme.BlueHover
		}
	} else {
		if pressed {
			bg = theme.Press
		} else if hovered {
			bg = theme.Hover
		}
	}
	d.Canvas.Rounded(d.Rect, 6, bg)
	iconRect := gfx.Rect{
		X:      d.Rect.X + (d.Rect.Width-16)/2,
		Y:      d.Rect.Y + (d.Rect.Height-16)/2,
		Width:  16,
		Height: 16,
	}
	d.Canvas.DrawIcon(titleSearchIcon, iconRect, ink)
}

func (t *quickJumpTrigger) takeEvents() (hoverOpen, clicked bool) {
	hoverOpen, clicked = t.hoverOpenPending, t.clickPending
	t.hoverOpenPending, t.clickPending = false, false
	return hoverOpen, clicked
}

func (t *quickJumpTrigger) View(active, canHoverOpen bool, anchorOut *gfx.Rect, dismissedOut *bool) v.Box {
	t.prepare()
	t.active = active
	t.canHoverOpen = canHoverOpen
	t.anchorOut = anchorOut
	t.dismissedOut = dismissedOut
	return v.Control("搜索", &t.handlers).Size(28, 28).Shrink(0).Draw(t.drawFn)
}

func (m *model) titlebar() {
	leading, trailing := v.TitlebarInsets()
	padL := max(float32(14), leading+10)
	padR := max(float32(14), trailing+10)
	var quickJumpAnchor v.Box

	v.Row().FillWidth().Height(titlebarHeight).Background(theme.Faint).PadLeft(padL).PadRight(padR).Items(v.Center).Gap(8).MovesWindow().Children(func() {
		if !m.Connected() {
			v.Spacer()
			return
		}

		permCount := 0
		for permCount < len(m.Tabs) && m.Tabs[permCount].Permanent() {
			permCount++
		}
		ev := m.strip.takeEvent()
		switch ev.kind {
		case tabActionActivate:
			m.updates.modalOpen = false
			m.updates.settingsOpen = false
			if m.NewIssue != nil && !m.NewIssue.Submitting {
				m.CloseNewIssue()
			}
			m.navigateToTab(ev.key)
		case tabActionClose:
			m.closeTab(ev.key, false)
		case tabActionContext:
			m.tabCtxKey = ev.key
			m.tabCtxRect = ev.rect
			m.tabCtxMenu = true
		case tabActionMove:
			m.MoveTab(ev.key, permCount+ev.target)
		}

		activeKey := ""
		if !m.IsSearchActive() && !m.updates.modalOpen && !m.updates.settingsOpen {
			if active := m.ActiveTab(); active != nil {
				activeKey = active.Key
			}
		}

		// 1. 独立固定在最左侧的永久标签（我的工作台）
		for i := range permCount {
			pt := m.Tabs[i]
			selected := pt.Key == activeKey
			bg := theme.Faint
			hoverBg := theme.Blue
			ink := theme.InkMuted
			if selected {
				bg = theme.White
				hoverBg = theme.White
				ink = theme.Accent
			}
			pLabel := pt.Title
			if pLabel == "" {
				pLabel = pt.Key
			}
			pBtn := components.Hoverable(
				v.ButtonBase(pLabel).Height(tabStripHeight-4).PadX(10).Radius(7).Background(bg),
				hoverBg, theme.BlueHover,
			)
			if selected {
				pBtn = pBtn.Border(1, theme.Border)
			}
			pBtn = pBtn.HitWith(pBtn.N().ID, pLabel, gfx.HitOptions{
				Role:     gfx.RoleTab,
				Selected: selected,
			})
			pBtn = pBtn.Children(func() {
				v.Row().Items(v.Center).Gap(6).Children(func() {
					v.Row().Size(14, 14).Draw(func(d *v.DrawContext) {
						d.Canvas.DrawIcon(tabHomeIcon, d.Rect, ink)
					})
					v.Text(pLabel).FontSize(13).Bold().Color(ink)
				})
			})
			if pBtn.Clicked() {
				m.updates.modalOpen = false
				m.updates.settingsOpen = false
				if m.NewIssue != nil && !m.NewIssue.Submitting {
					m.CloseNewIssue()
				}
				m.navigateToTab(pt.Key)
			}
		}

		// 2. 向左滚动箭头（未到最左才显示，否则不占空间）
		otherTabs := m.Tabs[permCount:]
		if m.strip.canScrollLeft() {
			leftBtn := components.IconButton(components.IconButtonSpec{
				Label:     "向左滚动标签",
				Icon:      titleChevronLeftIcon,
				Width:     24,
				Height:    28,
				IconSize:  14,
				Bg:        theme.Faint,
				HoverBg:   theme.Hover,
				PressBg:   theme.Press,
				Ink:       theme.InkMuted,
				Tooltip:   "向左滚动一个标签",
				SkipFocus: true,
			})
			if leftBtn.Clicked() {
				m.strip.scrollBy(-180)
			}
		}

		// 3. 可滚动的其余标签区域
		m.strip.View(otherTabs, activeKey)

		// 4. 向右滚动箭头（未到最右才显示，否则不占空间）
		if m.strip.canScrollRight() {
			rightBtn := components.IconButton(components.IconButtonSpec{
				Label:     "向右滚动标签",
				Icon:      titleChevronRightIcon,
				Width:     24,
				Height:    28,
				IconSize:  14,
				Bg:        theme.Faint,
				HoverBg:   theme.Hover,
				PressBg:   theme.Press,
				Ink:       theme.InkMuted,
				Tooltip:   "向右滚动一个标签",
				SkipFocus: true,
			})
			if rightBtn.Clicked() {
				m.strip.scrollBy(180)
			}
		}

		if m.strip.overflow() {
			allBg := theme.Faint
			allHover := theme.Hover
			allInk := theme.InkMuted
			if m.allTabsMenu {
				allBg = theme.Blue
				allHover = theme.BlueHover
				allInk = theme.Accent
			}
			allTabsBtn := components.IconButton(components.IconButtonSpec{
				Label:     "全部标签",
				Icon:      titleChevronDownIcon,
				Size:      28,
				IconSize:  16,
				Bg:        allBg,
				HoverBg:   allHover,
				PressBg:   theme.Press,
				Ink:       allInk,
				Tooltip:   "全部标签",
				SkipFocus: true,
			})
			if allTabsBtn.Clicked() {
				m.allTabsMenu = !m.allTabsMenu
			}
			v.Menu(allTabsBtn, &m.allTabsMenu, func(menu *v.MenuItems) {
				menu.Align(v.End)
				menu.Label(fmt.Sprintf("全部标签 (%d)", len(m.Tabs)))
				menu.Separator()
				for _, t := range m.Tabs {
					label := t.Title
					if label == "" {
						label = t.Key
					}
					if t.Key == activeKey {
						label = "✓ " + label
					}
					if menu.Item(label).Clicked() {
						m.updates.modalOpen = false
						m.updates.settingsOpen = false
						if m.NewIssue != nil && !m.NewIssue.Submitting {
							m.CloseNewIssue()
						}
						m.strip.revealKey = t.Key
						m.navigateToTab(t.Key)
					}
				}
			})
		}

		newActive := m.NewIssue != nil && m.NewIssue.Open && !m.updates.modalOpen && !m.updates.settingsOpen
		newBg := theme.Faint
		newHover := theme.Hover
		newInk := theme.InkMuted
		newTip := "新建工单"
		if newActive {
			newBg = theme.Blue
			newHover = theme.BlueHover
			newInk = theme.Accent
			newTip = "关闭新建工单"
		}
		newBtn := components.IconButton(components.IconButtonSpec{
			Label:     "新建工单",
			Icon:      titlePlusIcon,
			Size:      28,
			IconSize:  16,
			Bg:        newBg,
			HoverBg:   newHover,
			PressBg:   theme.Press,
			Ink:       newInk,
			Tooltip:   newTip,
			SkipFocus: true,
		})
		if newBtn.Clicked() {
			m.updates.modalOpen = false
			m.updates.settingsOpen = false
			if newActive {
				m.CloseNewIssue()
			} else {
				m.OpenNewIssue(nil)
			}
		}

		searchActive := m.IsSearchActive() && !newActive && !m.updates.modalOpen && !m.updates.settingsOpen
		if m.quickJumpCtrl == nil {
			m.quickJumpCtrl = newQuickJumpTrigger()
		}
		canHoverOpen := !m.quickJumpOpen && !m.quickJumpDismissed && !m.IsSearchActive()
		hoverOpenSearch, clickedSearch := m.quickJumpCtrl.takeEvents()
		if hoverOpenSearch && canHoverOpen {
			m.quickJumpOpen = true
			m.quickJumpFocusFrames = 2
			m.quickJumpLeaveAt = 0
			m.quickJumpErr = ""
			canHoverOpen = false
		}
		if clickedSearch {
			m.quickJumpOpen = false
			m.quickJumpDismissed = true
			m.quickJumpFocusFrames = 0
			m.quickJumpLeaveAt = 0
			m.quickJumpErr = ""
			m.updates.modalOpen = false
			m.updates.settingsOpen = false
			if searchActive {
				m.CloseSearch()
			} else {
				if m.NewIssue != nil && !m.NewIssue.Submitting {
					m.CloseNewIssue()
				}
				m.navigateToSearch()
			}
			canHoverOpen = false
		}
		// 移除黑框 Tooltip，避免与快速跳转浮层重叠；使用 v.Control 避免声明期读取 Hovered() 破坏全站 paintKept()
		quickJumpAnchor = m.quickJumpCtrl.View(searchActive, canHoverOpen, &m.quickJumpAnchorRect, &m.quickJumpDismissed)

		if len(m.ClosedTabs) > 0 {
			recentBg := theme.Faint
			recentHover := theme.Hover
			recentInk := theme.InkMuted
			if m.recentMenu {
				recentBg = theme.Blue
				recentHover = theme.BlueHover
				recentInk = theme.Accent
			}
			recentBtn := components.IconButton(components.IconButtonSpec{
				Label:     "最近关闭",
				Icon:      titleHistoryIcon,
				Size:      28,
				IconSize:  16,
				Bg:        recentBg,
				HoverBg:   recentHover,
				PressBg:   theme.Press,
				Ink:       recentInk,
				Tooltip:   fmt.Sprintf("最近关闭 %d 个标签 (Ctrl+Shift+T)", len(m.ClosedTabs)),
				SkipFocus: true,
			})
			if recentBtn.Clicked() {
				m.recentMenu = !m.recentMenu
			}
			v.Menu(recentBtn, &m.recentMenu, func(menu *v.MenuItems) {
				menu.Align(v.End)
				menu.Label("恢复最近关闭的标签")
				menu.Separator()
				limit := min(len(m.ClosedTabs), 10)
				for i := range limit {
					c := m.ClosedTabs[i]
					if menu.Item(c.Title).Clicked() {
						m.updates.modalOpen = false
						m.updates.settingsOpen = false
						m.ReopenClosed(i)
					}
				}
				menu.Separator()
				if menu.Item("清空关闭历史").Destructive().Clicked() {
					m.ClearClosedTabs()
				}
			})
		}

		if m.updates.showBadge() {
			tag := m.updates.release.Tag
			updateBtn := components.Hoverable(
				v.ButtonBase("发现新版本").Height(28).PadX(9).Radius(14).Background(theme.Success).
					Tooltip("发现新版本 "+tag+"，点击查看更新日志"),
				theme.SuccessHover, theme.SuccessPress,
			).Children(func() {
				v.Row().Height(28).Items(v.Center).Gap(4).Children(func() {
					v.Row().Size(14, 14).Draw(func(d *v.DrawContext) {
						d.Canvas.DrawIcon(titleUpdateIcon, d.Rect, theme.White)
					})
					v.Text("更新 " + tag).FontSize(12).Bold().Color(theme.White)
				})
			})
			if updateBtn.Clicked() {
				m.updates.settingsOpen = false
				m.updates.modalOpen = true
			}
		}

		themeTip := "切换深色模式"
		themeIcon := titleMoonIcon
		if m.darkMode {
			themeTip = "切换浅色模式"
			themeIcon = titleSunIcon
		}
		themeBtn := components.IconButton(components.IconButtonSpec{
			Label:     "切换主题",
			Icon:      themeIcon,
			Size:      28,
			IconSize:  16,
			Bg:        theme.Faint,
			HoverBg:   theme.Hover,
			PressBg:   theme.Press,
			Ink:       theme.InkMuted,
			Tooltip:   themeTip,
			SkipFocus: true,
		})
		if themeBtn.Clicked() {
			m.setDarkMode(!m.darkMode, true)
		}

		githubBtn := components.IconButton(components.IconButtonSpec{
			Label:     "GitHub",
			Icon:      titleGitHubIcon,
			Size:      28,
			IconSize:  16,
			Bg:        theme.Faint,
			HoverBg:   theme.Hover,
			PressBg:   theme.Press,
			Ink:       theme.InkMuted,
			Tooltip:   "RedDesk GitHub 主页",
			SkipFocus: true,
		})
		if githubBtn.Clicked() {
			m.openExternal("https://github.com/pen-huo-long/reddesk")
		}

		bm, hasAvatar := m.currentAvatarBitmap()
		avatar := components.Hoverable(
			v.ButtonBase("用户菜单").Size(28, 28).Radius(14).Background(theme.Accent).Tooltip("账号与设置"),
			gfx.RGB(52, 68, 172), gfx.RGB(41, 56, 148),
		).Children(func() {
			if hasAvatar {
				v.Row().Size(28, 28).Draw(func(d *v.DrawContext) {
					d.Canvas.DrawBitmap(bm, d.Rect)
				})
				return
			}
			v.Text(userInitials(m.Username)).Color(theme.White).Bold().FontSize(12)
		})
		if avatar.Clicked() {
			m.userMenu = !m.userMenu
		}
		v.Menu(avatar, &m.userMenu, func(menu *v.MenuItems) {
			menu.Align(v.End)
			label := strings.TrimSpace(m.Username)
			if label == "" {
				label = "当前用户"
			}
			menu.Label(label)
			menu.Separator()
			if menu.Item("设置").Clicked() {
				m.updates.modalOpen = false
				m.updates.settingsOpen = true
				m.updates.settingsTab = "updates"
			}
			menu.Separator()
			if menu.Item("断开连接").Destructive().Clicked() {
				m.Logout("")
			}
		})
	})

	if m.Connected() && quickJumpAnchor.Valid() && m.quickJumpOpen {
		v.Popover(quickJumpAnchor, &m.quickJumpOpen, v.PopoverSpec{
			Align:            v.End,
			Width:            276,
			Padding:          10,
			Offset:           2,
			NoDismiss:        true,
			Instant:          true,
			KeepOpenOnAnchor: true,
			InitialFocusID:   m.quickJumpInputID,
		}, func() {
			doJump := func() {
				var row r.Row
				if id, note, ok := parseQuickJump(m.quickJumpText); ok {
					row = r.Row{ID: id, Note: note}
				} else if c := m.MediaClient(); c != nil {
					raw := strings.TrimSpace(m.quickJumpText)
					candidate := raw
					if target, tok := linkrouter.ParseTargetURL(raw, c.Base()); tok {
						candidate = target
					}
					parsed, pok := c.ParseLink(candidate)
					if !pok {
						m.quickJumpErr = "请输入任务号（如 #12345）或 Redmine 工单/Wiki 链接"
						return
					}
					row = parsed
				} else {
					m.quickJumpErr = "请输入任务号，如 12345 或 #12345"
					return
				}
				m.quickJumpErr = ""
				m.quickJumpText = ""
				m.quickJumpOpen = false
				m.quickJumpFocusFrames = 0
				m.quickJumpLeaveAt = 0
				m.updates.modalOpen = false
				m.updates.settingsOpen = false
				if m.NewIssue != nil && !m.NewIssue.Submitting {
					m.CloseNewIssue()
				}
				m.navigateToRow(row, true)
			}
			escapeID := v.ID()
			if canvas := v.Canvas(); canvas != nil && canvas.Clicked(escapeID) {
				m.quickJumpOpen = false
				m.quickJumpDismissed = true
				m.quickJumpFocusFrames = 0
				m.quickJumpLeaveAt = 0
				m.quickJumpErr = ""
				return
			}
			panel := v.Column().FillWidth().Gap(6).Draw(func(d *v.DrawContext) {
				m.quickJumpPanelRect = d.Rect
				d.Canvas.SetEscapeTarget(escapeID)
			})
			panelHovered := panel.StateWithin().Hovered
			panelFocused := panel.StateWithin().Focused
			panel.Children(func() {
				components.Small("快速跳转（点击图标打开搜索）")
				v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
					v.Key("quick-jump-input")
					qf := v.TextField(&m.quickJumpText, "快速跳转", "任务号或 Redmine 链接").Basis(0).Grow(1)
					m.quickJumpInputID = qf.N().ID
					if m.quickJumpFocusFrames > 0 {
						m.quickJumpFocusFrames--
						if !qf.State().Focused {
							qf.RequestFocus()
						}
					}
					if qf.Submitted() {
						doJump()
					}
					if components.Hand(components.LabelButton("跳转", "快速跳转按钮").Primary().Height(30).PadX(10)).Clicked() {
						doJump()
					}
				})
				if m.quickJumpErr != "" {
					v.Text(m.quickJumpErr).FontSize(12).Color(theme.Warn)
				}
			})
			if v.Shortcut(0, "escape") {
				m.quickJumpOpen = false
				m.quickJumpDismissed = true
				m.quickJumpFocusFrames = 0
				m.quickJumpLeaveAt = 0
				m.quickJumpErr = ""
				return
			}
			page := v.CurrentPage()
			canvas := v.Canvas()
			pointerIn := page != nil && page.GetPointerIn()
			onAnchor := pointerIn && pointInRectPad(page.GetPointer(), m.quickJumpAnchorRect, 2)
			inCorridor := onAnchor || panelHovered
			if !inCorridor && pointerIn {
				inCorridor = pointInQuickJumpCorridor(page.GetPointer(), m.quickJumpAnchorRect, m.quickJumpPanelRect)
			}
			var now time.Duration
			if canvas != nil {
				now = canvas.Now()
			}
			if inCorridor || strings.TrimSpace(m.quickJumpText) != "" {
				m.quickJumpLeaveAt = 0
			} else if !panelFocused || !onAnchor {
				var hovered gfx.ID
				if canvas != nil {
					hovered = canvas.Hovered()
				}
				var anchorID gfx.ID
				if m.quickJumpCtrl != nil {
					anchorID = m.quickJumpCtrl.nodeID
				}
				movedToOther := !hovered.IsZero() && hovered != anchorID && !panelHovered
				if !pointerIn || movedToOther {
					m.quickJumpOpen = false
					m.quickJumpFocusFrames = 0
					m.quickJumpLeaveAt = 0
				} else {
					if m.quickJumpLeaveAt == 0 {
						m.quickJumpLeaveAt = now
						if m.quickJumpLeaveAt == 0 {
							m.quickJumpLeaveAt = time.Nanosecond
						}
					}
					const closeDelay = 60 * time.Millisecond
					if elapsed := now - m.quickJumpLeaveAt; elapsed >= closeDelay {
						m.quickJumpOpen = false
						m.quickJumpFocusFrames = 0
						m.quickJumpLeaveAt = 0
					} else if canvas != nil {
						canvas.RequestFrameIn(closeDelay - elapsed)
					}
				}
			}
		})
	}

	if ctxTab := m.findTabByKey(m.tabCtxKey); ctxTab != nil {
		v.MenuAt(&m.tabCtxMenu, m.tabCtxRect, func(menu *v.MenuItems) {
			if !ctxTab.Permanent() {
				pinLabel := "固定标签"
				if ctxTab.Pinned {
					pinLabel = "取消固定"
				}
				if menu.Item(pinLabel).Clicked() {
					m.TogglePin(ctxTab.Key)
				}
				if menu.Item("关闭当前").Clicked() {
					m.closeTab(ctxTab.Key, true)
				}
				menu.Separator()
			}
			if menu.Item("关闭其他未固定").Clicked() {
				m.CloseOtherUnpinned(ctxTab.Key)
				m.pruneViews()
			}
			if menu.Item("关闭右侧未固定").Clicked() {
				m.CloseRightUnpinned(ctxTab.Key)
				m.pruneViews()
			}
			if menu.Item("清理全部未固定").Destructive().Clicked() {
				m.CloseAllUnpinned()
				m.pruneViews()
			}
		})
	}
}

func (m *model) findTabByKey(key string) *workbench.Tab {
	for _, t := range m.Tabs {
		if t.Key == key {
			return t
		}
	}
	return nil
}
