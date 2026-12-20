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

func priorityBadgeStyle(priority string) (bg, fg gfx.Color) {
	p := strings.ToLower(strings.TrimSpace(priority))
	switch {
	case strings.Contains(p, "紧急") || strings.Contains(p, "立刻") || strings.Contains(p, "immediate") || strings.Contains(p, "urgent"):
		return gfx.RGB(220, 38, 38), theme.White
	case strings.Contains(p, "高") || strings.Contains(p, "high"):
		return gfx.RGB(254, 243, 199), gfx.RGB(180, 83, 9)
	case strings.Contains(p, "低") || strings.Contains(p, "low"):
		return gfx.RGB(241, 245, 249), gfx.RGB(100, 116, 139)
	default:
		return gfx.RGB(226, 232, 240), gfx.RGB(51, 65, 85)
	}
}

func (m *model) issueRowCard(row r.Row, bg gfx.Color) {
	label := row.Title
	if row.ID > 0 {
		label = fmt.Sprintf("#%d %s", row.ID, row.Title)
	}
	btn := components.HoverCard(v.ButtonBase(label).FillWidth().Background(bg).Radius(7).PadX(10).PadY(8)).Children(func() {
		v.Column().FillWidth().Gap(5).Children(func() {
			// 第 1 行：类型徽章 + 任务号 + 任务名
			v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
				if row.Kind != "" {
					kbg, kfg := trackerBadgeStyle(row.Kind)
					v.Row().Background(kbg).Radius(4).PadX(6).PadY(1).Shrink(0).Children(func() {
						v.Text(row.Kind).FontSize(11).Bold().Color(kfg)
					})
				}
				if row.ID > 0 {
					v.Text(fmt.Sprintf("#%d", row.ID)).FontSize(13).Bold().Color(theme.Accent).Shrink(0)
				}
				v.Text(row.Title).FontSize(14).Bold().Ellipsis().Basis(0).Grow(1)
			})
			// 第 2 行：优先级徽章 + 迷你完成度进度条/百分比 + 状态/项目/负责人/更新时间
			v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
				if row.Priority != "" {
					pbg, pfg := priorityBadgeStyle(row.Priority)
					v.Row().Background(pbg).Radius(4).PadX(6).PadY(1).Shrink(0).Children(func() {
						v.Text(row.Priority).FontSize(11).Bold().Color(pfg)
					})
				}
				if row.Wiki == "" {
					pct := min(max(row.Progress, 0), 100)
					v.Row().Items(v.Center).Gap(5).Shrink(0).Children(func() {
						v.Row().Size(34, 5).Draw(func(d *v.DrawContext) {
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
						v.Text(fmt.Sprintf("%d%%", pct)).FontSize(11).Color(theme.InkMuted).Shrink(0)
					})
				}
				meta := strings.Join(nonempty(row.State, row.Project, row.Owner, date(row.Updated)), " · ")
				if meta != "" {
					v.Text(meta).FontSize(12).Muted().Ellipsis().Basis(0).Grow(1)
				}
			})
		})
	})
	if btn.Clicked() {
		m.OpenRow(row, false)
	}
}
