package ui

import (
	"fmt"
	"strings"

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

func trackerBadgeStyle(kind string) (bg, fg gfx.Color) {
	k := strings.ToLower(strings.TrimSpace(kind))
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

func (m *model) issueRowCard(row r.Row, bg gfx.Color) {
	label := row.Title
	if row.ID > 0 {
		label = fmt.Sprintf("#%d %s", row.ID, row.Title)
	}
	btn := components.HoverCard(v.ButtonBase(label).FillWidth().Background(bg).Radius(7).PadX(10).PadY(8)).Children(func() {
		v.Column().FillWidth().Gap(5).Children(func() {
			// 第 1 行：定宽类型徽章 + 定宽任务号 + 任务名
			v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
				v.Row().Width(rowBadgeWidth).Shrink(0).Items(v.Center).Justify(v.Center).Children(func() {
					if row.Kind != "" {
						kbg, kfg := trackerBadgeStyle(row.Kind)
						v.Row().FillWidth().Background(kbg).Radius(4).PadX(4).PadY(1).Items(v.Center).Justify(v.Center).Children(func() {
							v.Text(row.Kind).FontSize(11).Bold().Color(kfg).Ellipsis()
						})
					}
				})
				if row.Wiki == "" {
					v.Row().Width(rowIssueIDWidth).Shrink(0).Items(v.Center).Children(func() {
						if row.ID > 0 {
							v.Text(fmt.Sprintf("#%d", row.ID)).FontSize(13).Bold().Color(theme.Accent)
						}
					})
				}
				v.Text(row.Title).FontSize(14).Bold().Ellipsis().Basis(0).Grow(1)
			})
			// 第 2 行：定宽状态徽章 + 定宽进度 + 定宽纯色优先级 + 其余元信息
			v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
				v.Row().Width(rowBadgeWidth).Shrink(0).Items(v.Center).Justify(v.Center).Children(func() {
					if row.State != "" {
						sbg, sfg := statusBadgeStyle(row.State)
						v.Row().FillWidth().Background(sbg).Radius(4).PadX(4).PadY(1).Items(v.Center).Justify(v.Center).Children(func() {
							v.Text(row.State).FontSize(11).Bold().Color(sfg).Ellipsis()
						})
					}
				})
				if row.Wiki == "" {
					pct := min(max(row.Progress, 0), 100)
					v.Row().Width(rowProgressWidth).Shrink(0).Items(v.Center).Gap(6).Children(func() {
						v.Row().Size(34, 5).Shrink(0).Draw(func(d *v.DrawContext) {
							d.Canvas.Rounded(d.Rect, 2.5, gfx.RGB(226, 232, 240))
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
					v.Row().Width(rowPriorityWidth).Shrink(0).Items(v.Center).Children(func() {
						if row.Priority != "" {
							pfg, pbold := priorityTextColor(row.Priority)
							txt := v.Text(row.Priority).FontSize(12).Color(pfg).Ellipsis()
							if pbold {
								txt.Bold()
							}
						}
					})
				} else if row.Priority != "" {
					v.Row().Width(rowPriorityWidth).Shrink(0).Items(v.Center).Children(func() {
						pfg, pbold := priorityTextColor(row.Priority)
						txt := v.Text(row.Priority).FontSize(12).Color(pfg).Ellipsis()
						if pbold {
							txt.Bold()
						}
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
