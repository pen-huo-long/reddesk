package ui

import (
	"sort"
	"strconv"

	v "github.com/vivaui/viva/ui"
	r "reddesk/internal/redmine"
)

// Keep a single scroll area for the description, journals and composer.
// Measure small groups so variable-height notes and embedded images are supported.
const historyWindowThreshold = 64
const historyGroupSize = 8
const historyGap = 12

type historyLayout struct {
	top, width       float32
	heights, offsets []float32
}

type historyGroup struct {
	index int
	box   v.Box
}

type historyFrame struct {
	groups []historyGroup
	first  v.Box
}

// offsets includes a trailing gap per group. Recompute only after measurement
// changes, so scrolling can locate the visible groups with a binary search.
func (l *historyLayout) reindex(start int) {
	for i := start; i < len(l.heights); i++ {
		l.offsets[i+1] = l.offsets[i] + l.heights[i] + historyGap
	}
}

func (l *historyLayout) visibleRange(offset, viewport float32) (int, int) {
	n := len(l.heights)
	first := sort.Search(n, func(i int) bool { return l.top+l.offsets[i+1]-historyGap >= offset-viewport })
	end := sort.Search(n, func(i int) bool { return l.top+l.offsets[i] > offset+2*viewport })
	return first, end
}

func (m *model) windowHistory(scroll v.Box, state *tabViewState, x *r.Issue, ctx richContext) historyFrame {
	rows := state.historyRows
	layout := &state.historyLayout
	if layout.width != state.contentWidth || layout.heights == nil {
		layout.width = state.contentWidth
		layout.heights = make([]float32, (len(rows)+historyGroupSize-1)/historyGroupSize)
		for i := range layout.heights {
			layout.heights[i] = float32(min(historyGroupSize, len(rows)-i*historyGroupSize))*88 - historyGap
		}
		layout.offsets = make([]float32, len(layout.heights)+1)
		layout.reindex(0)
	}
	pst := scroll.ScrollState()
	first, end := layout.visibleRange(pst.Offset, max(pst.Viewport, 400))
	n := len(layout.heights)
	target, bottom := n, n
	if state.targetNote > 0 {
		i := sort.Search(len(rows), func(i int) bool { return rows[i].noteNum >= state.targetNote })
		if i < len(rows) && rows[i].noteNum == state.targetNote {
			target = i / historyGroupSize
		}
	}
	if state.scrollToBottom > 0 {
		bottom = n - 1
	}
	var frame historyFrame
	for i := 0; i < n; {
		// Collapse each offscreen run while keeping jump destinations mounted.
		if (i < first || i >= end) && i != target && i != bottom {
			next := n
			if i < first {
				next = first
			}
			if target > i {
				next = min(next, target)
			}
			if bottom > i {
				next = min(next, bottom)
			}
			v.Key("history-spacer-" + strconv.Itoa(i))
			box := v.Column().FillWidth().Shrink(0).Height(layout.offsets[next] - layout.offsets[i] - historyGap)
			if i == 0 {
				frame.first = box
			}
			i = next
			continue
		}
		start := i * historyGroupSize
		group := rows[start:min(start+historyGroupSize, len(rows))]
		v.Key("history-group-" + strconv.Itoa(i))
		box := v.Column().FillWidth().Gap(historyGap).Shrink(0)
		if i == 0 {
			frame.first = box
		}
		box.Children(func() { m.historyRows(scroll, state, x, ctx, group) })
		frame.groups = append(frame.groups, historyGroup{i, box})
		i++
	}

	return frame
}

func (f historyFrame) measure(d *v.DrawContext, state *tabViewState, pst *v.ScrollState) {
	layout := &state.historyLayout
	if len(state.historyRows) <= historyWindowThreshold || len(layout.heights) == 0 || pst == nil {
		return
	}
	top := pst.Offset + f.first.Rect().Y - d.Rect.Y
	changed := layout.top != top
	layout.top = top
	dirty := len(layout.heights)
	var shift float32
	for _, g := range f.groups {
		rect := g.box.Rect()
		old := layout.heights[g.index]
		if rect.Height <= 0 || rect.Height == old {
			continue
		}
		layout.heights[g.index] = rect.Height
		dirty = min(dirty, g.index)
		changed = true
		if rect.Y+old <= d.Rect.Y {
			shift += rect.Height - old
		}
	}
	layout.reindex(dirty)
	if shift != 0 && !pst.Dragging() && state.jumpToNote == 0 && state.scrollToBottom == 0 {
		pst.ScrollTo(pst.Offset + shift)
	}
	if changed {
		d.Frame.RequestRelayout()
	}
}
