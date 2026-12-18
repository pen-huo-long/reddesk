package ui

import (
	"fmt"
	"strings"
	"time"

	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/store"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

func (m *model) dashboardView() {
	v.Column().Fill().PadX(24).PadY(18).Gap(14).Children(func() {
		components.Row(func() {
			v.Text("我的工作台").FontSize(22).Bold().Color(theme.Accent)
			v.Spacer()
			if components.Secondary("刷新全部") {
				m.RefreshAllWidgets()
			}
			toggleLabel := "自定义模块"
			if m.customizeOpen {
				toggleLabel = "完成自定义"
			}
			if components.Secondary(toggleLabel) {
				m.customizeOpen = !m.customizeOpen
			}
		})

		if m.Message != "" {
			components.Row(func() {
				v.Wrap(m.Message).Grow(1).Color(theme.Accent)
				if v.Button("×").Ghost().Clicked() {
					m.Message = ""
				}
			})
		}

		if m.customizeOpen {
			m.customizePanel()
		}

		v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12).Gap(14).Children(func() {
			if len(m.Widgets) == 0 {
				v.Column().FillWidth().Background(theme.Faint).Radius(10).Pad(24).Gap(8).Items(v.Center).Children(func() {
					components.Small("当前没有工作台模块，点击右上角“自定义模块”添加")
				})
				return
			}
			for i := 0; i < len(m.Widgets); i += 2 {
				v.Row().FillWidth().Items(v.Start).Gap(14).Children(func() {
					m.widgetCard(m.Widgets[i])
					if i+1 < len(m.Widgets) {
						m.widgetCard(m.Widgets[i+1])
					} else {
						v.Column().Basis(0).Grow(1)
					}
				})
			}
		})
	})
}

func (m *model) customizePanel() {
	v.Column().FillWidth().Background(theme.Faint).Radius(10).Pad(14).Gap(10).Children(func() {
		components.Title("工作台模块配置")
		if len(m.Widgets) > 0 {
			for i, w := range m.Widgets {
				v.Key(w.ID)
				components.Row(func() {
					v.Text(w.Title).Bold().Grow(1)
					if v.Button("上移").Outline().Disabled(i == 0).Label("上移 " + w.Title).Clicked() {
						m.MoveWidget(w.ID, -1)
					}
					if v.Button("下移").Outline().Disabled(i == len(m.Widgets)-1).Label("下移 " + w.Title).Clicked() {
						m.MoveWidget(w.ID, 1)
					}
					if v.Button("移除").Outline().Label("移除 " + w.Title).Clicked() {
						m.RemoveWidget(w.ID)
					}
				})
			}
		}
		v.Divider()
		components.Small("点击添加模块（支持内置视图或已保存的本地预设）：")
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
		if len(addable) == 0 {
			components.Small("已全部添加到工作台")
		} else {
			for i := 0; i < len(addable); i += 3 {
				v.Row().FillWidth().Gap(8).Children(func() {
					for j := i; j < min(i+3, len(addable)); j++ {
						cand := addable[j]
						v.Key(cand.ID)
						if components.Secondary("+ " + cand.Title) {
							m.AddWidget(cand)
						}
					}
				})
			}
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

func (m *model) widgetCard(w store.Widget) {
	ws := m.WidgetState(w.ID)
	v.Key(w.ID)
	v.Column().Basis(0).Grow(1).Background(theme.Faint).Radius(10).Pad(14).Gap(10).Children(func() {
		components.Row(func() {
			components.Title(w.Title)
			if w.Kind != store.WidgetWeekTime && ws.Total > 0 {
				components.Small(fmt.Sprintf("%d 项", ws.Total))
			}
			v.Spacer()
			if v.Button("刷新").Ghost().Disabled(ws.Busy).Label("刷新 " + w.Title).Clicked() {
				m.RefreshWidget(w.ID)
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
			m.weekTimeBody(ws)
			return
		}
		if len(ws.Rows) == 0 {
			components.Small("暂无待处理任务")
			return
		}
		for _, row := range ws.Rows {
			v.Key(row.Key())
			m.issueCompactRow(row)
		}
	})
}

func (m *model) issueCompactRow(row r.Row) {
	label := fmt.Sprintf("#%d %s", row.ID, row.Title)
	btn := v.ButtonBase(label).FillWidth().Background(theme.White).Radius(7).Pad(10).Children(func() {
		v.Column().FillWidth().Gap(4).Children(func() {
			components.Row(func() {
				tag := row.Kind
				if row.ID > 0 {
					if tag != "" {
						tag += " "
					}
					tag += fmt.Sprintf("#%d", row.ID)
				}
				v.Text(tag).FontSize(13).Bold().Color(theme.Accent)
				v.Spacer()
				components.Small(row.State)
			})
			v.Text(row.Title).FillWidth().Ellipsis().Bold()
			meta := strings.Join(nonempty(row.Project, row.Owner, date(row.Updated)), "  ·  ")
			if meta != "" {
				components.Small(meta)
			}
		})
	})
	if btn.Clicked() {
		m.OpenRow(row, false)
	}
}

func (m *model) weekTimeBody(ws *workbench.WidgetData) {
	if m.selectedTimeDay != "" && (m.selectedTimeDay < ws.WeekFrom || m.selectedTimeDay > ws.WeekTo) {
		m.selectedTimeDay = ""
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
				if selected {
					bg = theme.Blue
				}
				tip := fmt.Sprintf("%s %s（%g h）", weekdays[i], d, h)
				btn := v.ButtonBase(weekdays[i]).Basis(0).Grow(1).Background(bg).Radius(6).Pad(6).Tooltip(tip).Children(func() {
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
		v.Column().FillWidth().Background(theme.White).Radius(7).Pad(10).Gap(4).Children(func() {
			components.Row(func() {
				v.Text(fmt.Sprintf("%g h", e.Hours)).FontSize(13).Bold().Color(theme.Accent)
				components.Small(nonemptyJoin(" · ", e.Activity.Name, e.Project.Name))
				v.Spacer()
				components.Small(e.SpentOn)
			})
			if e.IssueID > 0 {
				title := e.Subject
				if title == "" {
					title = fmt.Sprintf("工单 #%d", e.IssueID)
				}
				label := fmt.Sprintf("#%d %s", e.IssueID, title)
				if v.Button(label).Ghost().FillWidth().Clicked() {
					m.OpenRow(r.Row{ID: e.IssueID, Title: e.Subject, Project: e.Project.Name}, false)
				}
			}
			if e.Comments != "" {
				v.Wrap(e.Comments).FillWidth().FontSize(13).Muted()
			}
		})
	}
}

func nonemptyJoin(sep string, ss ...string) string {
	return strings.Join(nonempty(ss...), sep)
}
