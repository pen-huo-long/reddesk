package ui

import (
	"fmt"
	"slices"
	"strings"

	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

func (m *model) sidebar() {
	if m.listVersion != m.ListVersion {
		m.listVersion = m.ListVersion
		m.list = v.ListState{}
		m.list.ScrollTo(0, v.ListStart)
	}
	components.Row(func() {
		mode := "工单"
		if m.Query.Wiki {
			mode = "Wiki"
		}
		v.Choice(&mode, []string{"工单", "Wiki"}, nil)
		if (mode == "Wiki") != m.Query.Wiki {
			m.Query = r.Query{Text: m.Query.Text, Projects: slices.Clone(m.Query.Projects), Wiki: mode == "Wiki", Titles: m.Query.Titles}
			m.filterOpens = filterOpens{}
			if m.Query.Wiki && strings.TrimSpace(m.Query.Text) == "" && len(m.Query.Projects) != 1 {
				m.panel = "筛选"
				m.PrepareWiki()
				return
			}
			m.panel = ""
			m.Run(false)
		}
		v.Spacer()
		for _, p := range []string{"筛选", "预设"} {
			if components.Secondary(p) {
				if m.panel == p {
					m.panel = ""
				} else {
					m.panel = p
					m.filterOpens = filterOpens{}
					m.filterSearch = ""
				}
			}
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
	switch m.panel {
	case "筛选":
		m.filters()
		return
	case "预设":
		m.saved()
		return
	}
	if !m.Query.Equal(m.Applied) {
		v.Wrap("回车执行搜索（自动保留当前筛选）").FillWidth().Color(theme.Warn)
	}
	if m.ShowingTodo() {
		components.Row(func() {
			v.Text("我的待办").FontSize(14).Bold().Color(theme.Accent)
			components.Small("指派给我 · 未关闭")
			v.Spacer()
		})
	} else {
		components.Row(func() {
			v.Paragraph(m.summary(m.Applied), 3).Grow(1).FontSize(13).Color(theme.Accent)
			if v.Button("返回待办").Ghost().Clicked() {
				m.Query = r.Query{}
				m.panel = ""
				m.Run(false)
			}
		})
	}
	if m.SearchErr != "" {
		v.Wrap(m.SearchErr).FillWidth().Color(theme.Warn)
		if components.Secondary("重试") {
			m.Run(m.Offset > 0)
		}
	}
	components.Row(func() {
		if m.Busy {
			components.Small("正在向服务器查询…")
		} else {
			components.Small(fmt.Sprintf("已载入 %d 项 · 已查 %d / %d", len(m.Rows), m.Offset, m.Total))
		}
		v.Spacer()
		if v.Button("刷新").Ghost().Disabled(m.Busy).Clicked() {
			m.Query = m.Applied.Clone()
			m.Run(false)
		}
	})
	before := m.Local
	v.TextField(&m.Local, "列表内过滤", "在已载入结果中查找…").FillWidth()
	if before != m.Local {
		m.list = v.ListState{}
		m.list.ScrollTo(0, v.ListStart)
	}
	rows := m.FilteredRows()
	if m.Local != "" {
		components.Small(fmt.Sprintf("本地匹配 %d / %d", len(rows), len(m.Rows)))
	}
	if len(rows) == 0 {
		if !m.Busy && m.SearchErr == "" {
			if m.More {
				components.Small("本页没有匹配项，继续加载可查看更多")
			} else {
				components.Small("没有匹配的结果")
			}
		}
		if m.Selected != "" {
			m.ClearDetail()
		}
		v.Spacer()
	} else {
		v.List(&m.list, len(rows), func(item v.ListRow) {
			x := rows[item.Index]
			item.Element.Height(91).Pad(10).Radius(7)
			if item.Selected() || item.Index == 0 && m.list.Selected() < 0 {
				item.Element.Background(theme.Blue)
			}
			v.Column().FillWidth().Gap(5).Children(func() {
				label := x.Kind
				if x.ID > 0 {
					label += fmt.Sprintf("   #%d", x.ID)
				}
				components.Row(func() {
					v.Text(label).Color(theme.Accent).FontSize(13).Bold()
					v.Spacer()
					components.Small(date(x.Updated))
				})
				v.Text(x.Title).FillWidth().Ellipsis().Bold()
				components.Small(strings.Join(nonempty(x.State, x.Project, x.Owner), "   ·   "))
			})
		}).Scrollbars().Fill()
		i := m.list.Selected()
		if i < 0 || i >= len(rows) {
			i = 0
		}
		if m.Selected != rows[i].Key() {
			m.tab = "详情"
			m.notes = ""
			m.showActivity = false
			m.selection = v.TextSelectionState{}
			m.headerSelection = v.TextSelectionState{}
			m.SelectRow(rows[i])
		}
	}
	if m.More {
		if v.Button("加载下一页").Outline().Disabled(m.Busy).FillWidth().Clicked() {
			m.Run(true)
		}
	}
}

func nonempty(ss ...string) []string {
	return slices.DeleteFunc(ss, func(s string) bool { return s == "" })
}
