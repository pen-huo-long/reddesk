package ui

import (
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

type toastKind uint8

const (
	toastInfo toastKind = iota
	toastSuccess
	toastWarn
)

const (
	toastSuccessDuration = 3 * time.Second
	toastWarnDuration    = 5 * time.Second
)

var (
	toastWarnIcon = gfx.Icon{ViewBox: 24, Stroke: 2.1, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: append(
		circleCommands(12, 12, 9),
		gfx.MoveTo(12, 7.5), gfx.LineTo(12, 13),
		gfx.MoveTo(12, 16.5), gfx.LineTo(12, 16.6),
	)}
	toastInfoIcon = gfx.Icon{ViewBox: 24, Stroke: 2.1, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: append(
		circleCommands(12, 12, 9),
		gfx.MoveTo(12, 11), gfx.LineTo(12, 16.5),
		gfx.MoveTo(12, 7.5), gfx.LineTo(12, 7.6),
	)}
)

func classifyToast(msg string) toastKind {
	for _, kw := range []string{"失败", "无法", "不可用", "已存在", "不支持", "暂停", "错误"} {
		if strings.Contains(msg, kw) {
			return toastWarn
		}
	}
	for _, kw := range []string{"已", "完成", "发送", "保存", "更新", "删除", "创建", "复制", "添加", "登记"} {
		if strings.Contains(msg, kw) {
			return toastSuccess
		}
	}
	return toastInfo
}

func (m *model) showToast(msg string) {
	m.Message = msg
	m.msgSeq++
}

func (m *model) syncToast() {
	if m.Message == "" {
		m.msgLastText = ""
		m.msgShownAt = 0
		m.msgShownSeq = m.msgSeq
		return
	}
	kind := classifyToast(m.Message)
	timeout := toastSuccessDuration
	if kind == toastWarn {
		timeout = toastWarnDuration
	}
	canvas := v.Canvas()
	var now time.Duration
	if canvas != nil {
		now = canvas.Now()
	}
	if m.Message != m.msgLastText || m.msgSeq != m.msgShownSeq {
		m.msgLastText = m.Message
		m.msgShownSeq = m.msgSeq
		m.msgShownAt = now
		if m.msgShownAt == 0 {
			m.msgShownAt = time.Nanosecond
		}
		if canvas != nil {
			canvas.RequestFrameIn(timeout)
		}
		return
	}
	if canvas != nil && now > 0 {
		elapsed := now - m.msgShownAt
		if elapsed >= timeout {
			m.Message = ""
			m.msgLastText = ""
			m.msgShownAt = 0
			return
		}
		canvas.RequestFrameIn(timeout - elapsed)
	}
}

func (m *model) toastOverlay() {
	msg := strings.TrimSpace(m.Message)
	if msg == "" {
		return
	}
	kind := classifyToast(msg)
	icon := toastInfoIcon
	accent := theme.Accent
	border := theme.Border
	switch kind {
	case toastSuccess:
		icon = glCheckIcon
		accent = theme.Success
		border = theme.Success
	case toastWarn:
		icon = toastWarnIcon
		accent = theme.Warn
		border = theme.WarnPanelBorder
	}

	vp := v.PageBounds()
	maxW := min(float32(480), max(vp.Width-48, 220))
	v.Overlay(v.OverlaySpec{Band: v.LayerPaneChrome, Bounds: vp}).Children(func() {
		v.Column().Fill().Items(v.Center).PadTop(titlebarHeight + 12).Children(func() {
			card := v.Row().MaxWidth(maxW).Background(theme.White).Radius(10).Border(1, border).Shadow(gfx.ShadowMD).
				PadLeft(14).PadRight(8).PadY(8).Items(v.Center).Gap(8).Draw(func(d *v.DrawContext) {
				d.Canvas.Block(d.Rect)
			})
			card.Children(func() {
				v.Icon(icon).Size(16, 16).Color(accent).Shrink(0)
				v.Wrap(msg).FontSize(13).Color(theme.Text).Shrink(1)
				closeBtn := components.IconButton(components.IconButtonSpec{
					Label:     "关闭提示",
					Icon:      tabCloseIcon,
					Size:      22,
					IconSize:  12,
					Radius:    5,
					Bg:        components.TransparentSlot,
					HoverBg:   theme.Hover,
					PressBg:   theme.Press,
					Ink:       theme.InkMuted,
					SkipFocus: true,
				})
				if closeBtn.Clicked() {
					m.Message = ""
					m.msgLastText = ""
					m.msgShownAt = 0
				}
			})
		})
	})
}
