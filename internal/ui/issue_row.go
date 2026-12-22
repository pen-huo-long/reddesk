package ui

import (
	"fmt"
	"strings"
	"sync"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

const (
	rowBadgeWidth    float32 = 72
	rowIssueIDWidth  float32 = 60
	rowProgressWidth float32 = 74
	rowPriorityWidth float32 = 72
)

type issueRowLayout struct {
	kindW  float32
	idW    float32
	stateW float32
	prioW  float32
}

type issueRowMemoKey struct {
	id       int
	wiki     string
	kind     string
	title    string
	state    string
	priority string
	owner    string
	project  string
	updated  string
	progress int
	layout   issueRowLayout
	dark     bool
}

func makeIssueRowMemoKey(row r.Row, layout issueRowLayout, dark bool) issueRowMemoKey {
	return issueRowMemoKey{
		id:       row.ID,
		wiki:     row.Wiki,
		kind:     row.Kind,
		title:    row.Title,
		state:    row.State,
		priority: row.Priority,
		owner:    row.Owner,
		project:  row.Project,
		updated:  row.Updated,
		progress: row.Progress,
		layout:   layout,
		dark:     dark,
	}
}

func defaultIssueRowLayout() issueRowLayout {
	return issueRowLayout{
		kindW:  rowBadgeWidth,
		idW:    rowIssueIDWidth,
		stateW: rowBadgeWidth,
		prioW:  rowPriorityWidth,
	}
}

func estimateTextWidth(s string, size float32) float32 {
	var w float32
	for _, rn := range s {
		if rn <= 0x7f {
			w += size * 0.62
		} else {
			w += size * 1.05
		}
	}
	return w
}

func measureStyledWidth(canvas *gfx.Canvas, s string, size float32, bold bool) float32 {
	if s == "" {
		return 0
	}
	if canvas != nil {
		weight := gfx.WeightRegular
		if bold {
			weight = gfx.WeightBold
		}
		if w := canvas.TextWidthStyle(s, gfx.TextStyle{Size: size, Weight: weight}); w > 0 {
			return w
		}
	}
	return estimateTextWidth(s, size)
}

type rowLayoutCacheEntry struct {
	key    rowLayoutCacheKey
	layout issueRowLayout
}

type rowLayoutCacheKey struct {
	length  int
	firstID int
	lastID  int
	firstK  string
	lastK   string
	firstS  string
	lastS   string
	firstP  string
	lastP   string
	hasCnv  bool
}

var (
	rowMeasureMu   sync.Mutex
	kindWidthCache = make(map[string]float32, 16)
	rowLayoutCache = make([]rowLayoutCacheEntry, 0, 16)
)

func cachedKindWidth(canvas *gfx.Canvas, kind string) float32 {
	if kind == "" {
		return 0
	}
	if canvas == nil {
		return measureStyledWidth(nil, kind, 12, true)
	}
	rowMeasureMu.Lock()
	if w, ok := kindWidthCache[kind]; ok {
		rowMeasureMu.Unlock()
		return w
	}
	rowMeasureMu.Unlock()
	w := measureStyledWidth(canvas, kind, 12, true)
	rowMeasureMu.Lock()
	if len(kindWidthCache) >= 32 {
		clear(kindWidthCache)
	}
	kindWidthCache[kind] = w
	rowMeasureMu.Unlock()
	return w
}

func makeRowLayoutCacheKey(rows []r.Row, hasCanvas bool) rowLayoutCacheKey {
	first, last := rows[0], rows[len(rows)-1]
	return rowLayoutCacheKey{
		length:  len(rows),
		firstID: first.ID,
		lastID:  last.ID,
		firstK:  first.Kind,
		lastK:   last.Kind,
		firstS:  first.State,
		lastS:   last.State,
		firstP:  first.Priority,
		lastP:   last.Priority,
		hasCnv:  hasCanvas,
	}
}

func measureIssueRowLayout(rows []r.Row) issueRowLayout {
	canvas := v.Canvas()
	if len(rows) == 0 {
		return defaultIssueRowLayout()
	}
	if canvas != nil {
		key := makeRowLayoutCacheKey(rows, true)
		rowMeasureMu.Lock()
		for i := range rowLayoutCache {
			if rowLayoutCache[i].key == key {
				res := rowLayoutCache[i].layout
				rowMeasureMu.Unlock()
				return res
			}
		}
		rowMeasureMu.Unlock()
		res := measureIssueRowLayoutWithCanvas(rows, canvas)
		rowMeasureMu.Lock()
		if len(rowLayoutCache) >= 16 {
			copy(rowLayoutCache, rowLayoutCache[1:])
			rowLayoutCache = rowLayoutCache[:len(rowLayoutCache)-1]
		}
		rowLayoutCache = append(rowLayoutCache, rowLayoutCacheEntry{key: key, layout: res})
		rowMeasureMu.Unlock()
		return res
	}
	return measureIssueRowLayoutWithCanvas(rows, nil)
}

func baseShortTrackerWidth(canvas *gfx.Canvas) float32 {
	var maxW float32
	for _, s := range []string{"Bug", "Task", "Test"} {
		if w := measureStyledWidth(canvas, s, 12, true); w > maxW {
			maxW = w
		}
	}
	return min(max(maxW+6, 28), 44)
}

func measureIssueRowLayoutWithCanvas(rows []r.Row, canvas *gfx.Canvas) issueRowLayout {
	if len(rows) == 0 {
		return defaultIssueRowLayout()
	}
	baseKindW := baseShortTrackerWidth(canvas)
	var maxShortKind, maxID, maxState, maxPrio float32
	for _, row := range rows {
		if row.Kind != "" {
			if w := measureStyledWidth(canvas, row.Kind, 12, true); w+6 <= baseKindW && w > maxShortKind {
				maxShortKind = w
			}
		}
		if row.Wiki == "" && row.ID > 0 {
			if w := measureStyledWidth(canvas, fmt.Sprintf("#%d", row.ID), 13, true); w > maxID {
				maxID = w
			}
		}
		if row.State != "" {
			if w := measureStyledWidth(canvas, row.State, 11, true); w > maxState {
				maxState = w
			}
		}
		if row.Priority != "" {
			if w := measureStyledWidth(canvas, row.Priority, 12, true); w > maxPrio {
				maxPrio = w
			}
		}
	}
	var l issueRowLayout
	if maxShortKind > 0 {
		l.kindW = min(max(maxShortKind+6, 28), baseKindW)
	} else {
		l.kindW = baseKindW
	}
	if maxID > 0 {
		l.idW = min(max(maxID+6, 38), 76)
	}
	if maxState > 0 {
		l.stateW = min(max(maxState+14, 44), 88)
	}
	if maxPrio > 0 {
		l.prioW = min(max(maxPrio+6, 24), 76)
	}
	return l
}

func trackerBadgeStyle(kind string) (bg, fg gfx.Color) {
	k := strings.ToLower(strings.TrimSpace(kind))
	if theme.Dark {
		switch {
		case strings.Contains(k, "bug") || strings.Contains(k, "缺陷") || strings.Contains(k, "错误") || strings.Contains(k, "故障"):
			return gfx.RGB(69, 26, 26), gfx.RGB(252, 165, 165)
		case strings.Contains(k, "task") || strings.Contains(k, "任务") || strings.Contains(k, "事务"):
			return gfx.RGB(23, 37, 84), gfx.RGB(147, 197, 253)
		case strings.Contains(k, "feature") || strings.Contains(k, "功能") || strings.Contains(k, "需求"):
			return gfx.RGB(20, 83, 45), gfx.RGB(134, 239, 172)
		case strings.Contains(k, "support") || strings.Contains(k, "支持") || strings.Contains(k, "运维"):
			return gfx.RGB(22, 78, 99), gfx.RGB(103, 232, 249)
		case strings.Contains(k, "wiki"):
			return gfx.RGB(59, 7, 100), gfx.RGB(216, 180, 254)
		default:
			return gfx.RGB(39, 46, 60), gfx.RGB(203, 213, 225)
		}
	}
	switch {
	case strings.Contains(k, "bug") || strings.Contains(k, "缺陷") || strings.Contains(k, "错误") || strings.Contains(k, "故障"):
		return gfx.RGB(254, 226, 226), gfx.RGB(185, 28, 28)
	case strings.Contains(k, "task") || strings.Contains(k, "任务") || strings.Contains(k, "事务"):
		return gfx.RGB(219, 234, 254), gfx.RGB(29, 78, 216)
	case strings.Contains(k, "feature") || strings.Contains(k, "功能") || strings.Contains(k, "需求"):
		return gfx.RGB(220, 252, 231), gfx.RGB(21, 128, 61)
	case strings.Contains(k, "support") || strings.Contains(k, "支持") || strings.Contains(k, "运维"):
		return gfx.RGB(207, 250, 254), gfx.RGB(14, 116, 144)
	case strings.Contains(k, "wiki"):
		return gfx.RGB(243, 232, 255), gfx.RGB(126, 34, 206)
	default:
		return gfx.RGB(241, 245, 249), gfx.RGB(71, 85, 105)
	}
}

func statusBadgeStyle(state string) (bg, fg gfx.Color) {
	s := strings.ToLower(strings.TrimSpace(state))
	if theme.Dark {
		switch {
		case strings.Contains(s, "新建") || strings.Contains(s, "new") || strings.Contains(s, "待处理"):
			return gfx.RGB(30, 58, 138), gfx.RGB(191, 219, 254)
		case strings.Contains(s, "处理中") || strings.Contains(s, "进行中") || strings.Contains(s, "开发中") || strings.Contains(s, "in progress"):
			return gfx.RGB(120, 53, 15), gfx.RGB(253, 230, 138)
		case strings.Contains(s, "已解决") || strings.Contains(s, "已完成") || strings.Contains(s, "待回归") || strings.Contains(s, "待验证") || strings.Contains(s, "resolved"):
			return gfx.RGB(20, 83, 45), gfx.RGB(187, 247, 208)
		case strings.Contains(s, "已关闭") || strings.Contains(s, "已拒绝") || strings.Contains(s, "closed") || strings.Contains(s, "rejected"):
			return gfx.RGB(39, 46, 60), gfx.RGB(160, 174, 192)
		case strings.Contains(s, "反馈") || strings.Contains(s, "挂起") || strings.Contains(s, "阻塞") || strings.Contains(s, "feedback"):
			return gfx.RGB(76, 29, 149), gfx.RGB(233, 213, 255)
		default:
			return gfx.RGB(45, 55, 72), gfx.RGB(226, 232, 240)
		}
	}
	switch {
	case strings.Contains(s, "新建") || strings.Contains(s, "new") || strings.Contains(s, "待处理"):
		return gfx.RGB(219, 234, 254), gfx.RGB(29, 78, 216)
	case strings.Contains(s, "处理中") || strings.Contains(s, "进行中") || strings.Contains(s, "开发中") || strings.Contains(s, "in progress"):
		return gfx.RGB(254, 243, 199), gfx.RGB(180, 83, 9)
	case strings.Contains(s, "已解决") || strings.Contains(s, "已完成") || strings.Contains(s, "待回归") || strings.Contains(s, "待验证") || strings.Contains(s, "resolved"):
		return gfx.RGB(220, 252, 231), gfx.RGB(21, 128, 61)
	case strings.Contains(s, "已关闭") || strings.Contains(s, "已拒绝") || strings.Contains(s, "closed") || strings.Contains(s, "rejected"):
		return gfx.RGB(241, 245, 249), gfx.RGB(71, 85, 105)
	case strings.Contains(s, "反馈") || strings.Contains(s, "挂起") || strings.Contains(s, "阻塞") || strings.Contains(s, "feedback"):
		return gfx.RGB(243, 232, 255), gfx.RGB(126, 34, 206)
	default:
		return gfx.RGB(226, 232, 240), gfx.RGB(51, 65, 85)
	}
}

func priorityTextColor(priority string) (fg gfx.Color, bold bool) {
	p := strings.ToLower(strings.TrimSpace(priority))
	if theme.Dark {
		switch {
		case strings.Contains(p, "紧急") || strings.Contains(p, "立刻") || strings.Contains(p, "immediate") || strings.Contains(p, "urgent"):
			return gfx.RGB(248, 113, 113), true
		case strings.Contains(p, "高") || strings.Contains(p, "high"):
			return gfx.RGB(251, 191, 36), true
		case strings.Contains(p, "低") || strings.Contains(p, "low"):
			return gfx.RGB(148, 163, 184), false
		default:
			return gfx.RGB(203, 213, 225), false
		}
	}
	switch {
	case strings.Contains(p, "紧急") || strings.Contains(p, "立刻") || strings.Contains(p, "immediate") || strings.Contains(p, "urgent"):
		return gfx.RGB(220, 38, 38), true
	case strings.Contains(p, "高") || strings.Contains(p, "high"):
		return gfx.RGB(180, 83, 9), true
	case strings.Contains(p, "低") || strings.Contains(p, "low"):
		return gfx.RGB(100, 116, 139), false
	default:
		return gfx.RGB(51, 65, 85), false
	}
}

func renderStatusBadge(state string, fill bool) {
	if strings.TrimSpace(state) == "" {
		return
	}
	sbg, sfg := statusBadgeStyle(state)
	box := v.Row().Background(sbg).Radius(4).PadX(6).PadY(1).Items(v.Center).Justify(v.Center)
	if fill {
		box = box.FillWidth().PadX(4)
	}
	box.Children(func() {
		v.Text(state).FontSize(11).Bold().Color(sfg).Ellipsis()
	})
}

func renderPriorityText(priority string) {
	if strings.TrimSpace(priority) == "" {
		return
	}
	pfg, pbold := priorityTextColor(priority)
	txt := v.Text(priority).FontSize(12).Color(pfg).Ellipsis()
	if pbold {
		txt.Bold()
	}
}

func renderProgressBar(pct int) {
	pct = min(max(pct, 0), 100)
	v.Row().Width(rowProgressWidth).Shrink(0).Items(v.Center).Gap(6).Children(func() {
		v.Row().Size(34, 5).Shrink(0).Draw(func(d *v.DrawContext) {
			d.Canvas.Rounded(d.Rect, 2.5, theme.ProgressTrack)
			if pct > 0 {
				barColor := theme.Accent
				if pct >= 100 {
					barColor = theme.Success
				}
				w := d.Rect.Width * float32(pct) / 100
				d.Canvas.Rounded(gfx.Rect{X: d.Rect.X, Y: d.Rect.Y, Width: max(w, 3), Height: d.Rect.Height}, 2.5, barColor)
			}
		})
		v.Text(fmt.Sprintf("%d%%", pct)).FontSize(11).Color(theme.InkMuted).Width(34).Shrink(0)
	})
}

func (m *model) issueRowCard(row r.Row, bg gfx.Color, layout issueRowLayout) {
	label := row.Title
	if row.ID > 0 {
		label = fmt.Sprintf("#%d %s", row.ID, row.Title)
	}
	btn := components.HoverCard(v.ButtonBase(label).FillWidth().Background(bg).Radius(7).PadX(10).PadY(8)).Children(func() {
		v.Column().FillWidth().Gap(5).Children(func() {
			// 第 1 行：紧凑对齐短类型（Test/Bug/Task）+ 长类型单独后移任务号 + 定宽任务号 + 任务名
			v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
				if layout.kindW > 0 {
					kindW := layout.kindW
					if row.Kind != "" {
						ownW := cachedKindWidth(v.Canvas(), row.Kind) + 4
						if ownW > kindW {
							kindW = min(ownW, 96)
						}
					}
					v.Row().Width(kindW).Shrink(0).Items(v.Center).Children(func() {
						if row.Kind != "" {
							_, kfg := trackerBadgeStyle(row.Kind)
							v.Text(row.Kind).FontSize(12).Bold().Color(kfg).Ellipsis()
						}
					})
				}
				if row.Wiki == "" && layout.idW > 0 {
					v.Row().Width(layout.idW).Shrink(0).Items(v.Center).Children(func() {
						if row.ID > 0 {
							v.Text(fmt.Sprintf("#%d", row.ID)).FontSize(13).Bold().Color(theme.Accent)
						}
					})
				}
				v.Text(row.Title).FontSize(14).Bold().Ellipsis().Basis(0).Grow(1)
			})
			// 第 2 行：动态定宽状态徽章 + 定宽进度 + 动态定宽纯色优先级 + 其余元信息
			v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
				if layout.stateW > 0 {
					v.Row().Width(layout.stateW).Shrink(0).Items(v.Center).Justify(v.Center).Children(func() {
						renderStatusBadge(row.State, true)
					})
				}
				if row.Wiki == "" {
					renderProgressBar(row.Progress)
				}
				if layout.prioW > 0 {
					v.Row().Width(layout.prioW).Shrink(0).Items(v.Center).Children(func() {
						renderPriorityText(row.Priority)
					})
				}
				meta := strings.Join(nonempty(row.Project, row.Owner, date(row.Updated)), " · ")
				if meta != "" {
					v.Text(meta).FontSize(12).Muted().Ellipsis().Basis(0).Grow(1)
				}
			})
		})
	})
	if btn.Clicked() {
		m.navigateToRow(row, false)
	}
}
