package ui

import (
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/theme"
)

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
