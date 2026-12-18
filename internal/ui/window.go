package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	r "reddesk/internal/redmine"
	"reddesk/internal/store"
)

var (
	accent = gfx.RGB(66, 84, 196)
	faint  = gfx.RGB(246, 248, 252)
	blue   = gfx.RGB(231, 237, 255)
	white  = gfx.RGB(255, 255, 255)
	warn   = gfx.RGB(186, 61, 48)
)

func row(body func()) { v.Row().FillWidth().Items(v.Center).Gap(9).Children(body) }

func small(s string) { v.Text(s).FontSize(13).Muted().Ellipsis() }

func title(s string) { v.Text(s).FontSize(17).Bold() }

func secondary(s string) bool { return v.Button(s).Outline().Clicked() }

func (m *model) page() {
	if m.auto {
		m.auto = false
		m.login()
	}
	v.Column().Fill().Background(white).Children(func() {
		if m.client == nil {
			m.signIn()
			return
		}
		v.Row().FillWidth().PadX(18).Height(64).Items(v.Center).Gap(14).Children(func() {
			v.Text("RedDesk").FontSize(23).Bold().Color(accent)
			submitted := v.TextField(&m.query.Text, "搜索", "关键词、#编号、工单或 Wiki 链接").Grow(1).Submitted()
			v.Checkbox(&m.narrowed, "保留筛选")
			if v.Button("搜索").Clicked() || submitted {
				if !m.narrowed {
					m.query = r.Query{Text: m.query.Text, Wiki: m.query.Wiki}
				}
				m.panel = ""
				m.focus = false
				m.run(false)
			}
			if secondary("我的待办") {
				m.narrowed = false
				m.query = r.Query{Mine: true, Status: -1}
				m.panel = ""
				m.focus = false
				m.run(false)
			}
			small(m.username + " · 只读")
			if v.Button("断开").Ghost().Clicked() {
				m.disconnect("")
			}
		})
		if m.client == nil {
			return
		}
		v.Divider()
		v.Row().Fill().Children(func() {
			if !m.focus {
				v.Column().Width(m.split.Pos).FillHeight().Background(faint).Pad(14).Gap(11).Children(m.sidebar)
				v.Splitter(&m.split).Mins(320, 540).Label("调整列表宽度")
			}
			v.Column().Grow(1).FillHeight().PadX(24).PadY(16).Gap(13).Children(m.content)
		})
	})
}

func (m *model) signIn() {
	v.Column().Fill().Items(v.Center).Justify(v.Center).Background(faint).Children(func() {
		v.Column().Width(460).Pad(32).Radius(14).Gap(16).Background(white).Children(func() {
			v.Text("RedDesk").FontSize(28).Bold().Color(accent)
			title("连接 Redmine")
			if m.connecting {
				v.Text("正在验证账号…")
				if secondary("取消") {
					m.disconnect("")
				}
				return
			}
			v.Text("实例地址")
			v.TextField(&m.base, "实例地址", "https://example.org/redmine").FillWidth()
			v.Text("个人 API Key")
			submit := v.TextField(&m.key, "个人 API Key", "仅用于本次会话").Secure().FillWidth().Submitted()
			if m.err != "" {
				v.Wrap(m.err).FillWidth().Color(warn)
			}
			if v.Button("连接并查看我的待办").FillWidth().Clicked() || submit {
				m.login()
			}
			small("只读访问 · 密钥不写入磁盘 · 预设按账号保存在本机")
		})
	})
}

func (m *model) sidebar() {
	row(func() {
		mode := "工单"
		if m.query.Wiki {
			mode = "Wiki"
		}
		v.Choice(&mode, []string{"工单", "Wiki"}, nil)
		if (mode == "Wiki") != m.query.Wiki {
			m.query = r.Query{Text: m.query.Text, Project: m.query.Project, Wiki: mode == "Wiki", Titles: m.query.Titles}
			if m.query.Wiki && m.query.Text == "" && m.query.Project == 0 {
				m.panel = "筛选"
				m.rows = nil
				m.clearDetail()
				m.search.stop()
				m.busy = false
				m.searchErr = ""
				m.applied = m.query
				m.offset = 0
				m.total = 0
				m.more = false
				return
			}
			m.panel = ""
			m.run(false)
		}
		v.Spacer()
		for _, p := range []string{"筛选", "预设"} {
			if secondary(p) {
				if m.panel == p {
					m.panel = ""
				} else {
					m.panel = p
				}
			}
		}
	})
	if m.message != "" {
		row(func() {
			v.Wrap(m.message).Grow(1).Color(accent)
			if v.Button("×").Ghost().Clicked() {
				m.message = ""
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
	if m.query != m.applied {
		v.Wrap("回车执行搜索 · 勾选保留筛选可缩小范围").FillWidth().Color(warn)
	}
	v.Paragraph(m.summary(m.applied), 3).FillWidth().FontSize(13).Color(accent)
	if m.searchErr != "" {
		v.Wrap(m.searchErr).FillWidth().Color(warn)
		if secondary("重试") {
			m.run(m.offset > 0)
		}
	}
	row(func() {
		if m.busy {
			small("正在向服务器查询…")
		} else {
			small(fmt.Sprintf("已载入 %d 项 · 已查 %d / %d", len(m.rows), m.offset, m.total))
		}
		v.Spacer()
		if v.Button("刷新").Ghost().Disabled(m.busy).Clicked() {
			m.query = m.applied
			m.run(false)
		}
	})
	before := m.local
	v.TextField(&m.local, "列表内过滤", "在已载入结果中查找…").FillWidth()
	if before != m.local {
		m.list = v.ListState{}
		m.list.ScrollTo(0, v.ListStart)
	}
	rows := m.filteredRows()
	if m.local != "" {
		small(fmt.Sprintf("本地匹配 %d / %d", len(rows), len(m.rows)))
	}
	if len(rows) == 0 {
		if !m.busy && m.searchErr == "" {
			if m.more {
				small("本页没有匹配项，继续加载可查看更多")
			} else {
				small("没有匹配的结果")
			}
		}
		if m.selected != "" {
			m.clearDetail()
		}
		v.Spacer()
	} else {
		v.List(&m.list, len(rows), func(item v.ListRow) {
			x := rows[item.Index]
			item.Element.Height(91).Pad(10).Radius(7)
			if item.Selected() || item.Index == 0 && m.list.Selected() < 0 {
				item.Element.Background(blue)
			}
			v.Column().FillWidth().Gap(5).Children(func() {
				label := x.Kind
				if x.ID > 0 {
					label += fmt.Sprintf("   #%d", x.ID)
				}
				row(func() { v.Text(label).Color(accent).FontSize(13).Bold(); v.Spacer(); small(date(x.Updated)) })
				v.Text(x.Title).FillWidth().Ellipsis().Bold()
				small(strings.Join(nonempty(x.State, x.Project, x.Owner), "   ·   "))
			})
		}).Fill()
		i := m.list.Selected()
		if i < 0 || i >= len(rows) {
			i = 0
		}
		m.selectRow(rows[i])
	}
	if m.more {
		if v.Button("加载下一页").Outline().Disabled(m.busy).FillWidth().Clicked() {
			m.run(true)
		}
	}
}

func nonempty(ss ...string) []string {
	return slices.DeleteFunc(ss, func(s string) bool { return s == "" })
}

func refName(a []r.Ref, id int) string {
	switch id {
	case 0:
		return "不限"
	case -1:
		return "未关闭"
	case -2:
		return "已关闭"
	}
	for _, x := range a {
		if x.ID == id {
			return x.Name
		}
	}
	return fmt.Sprintf("#%d", id)
}

func pick(label string, value *int, refs []r.Ref) {
	ids := []int{0}
	if label == "状态" {
		ids = append(ids, -1, -2)
	}
	for _, x := range refs {
		ids = append(ids, x.ID)
	}
	if !slices.Contains(ids, *value) {
		ids = append(ids, *value)
	}
	row(func() {
		v.Text(label).Width(62)
		v.Select(value, ids, func(i int) string { return refName(refs, i) }).Grow(1)
	})
}

func (m *model) summary(q r.Query) string {
	a := []string{}
	if q.Text != "" {
		a = append(a, "“"+q.Text+"”")
	}
	if q.Project != 0 {
		a = append(a, refName(m.catalog.Projects, q.Project))
	}
	if q.Wiki {
		a = append(a, "Wiki")
	} else {
		if q.Mine {
			a = append(a, "指派给我")
		}
		if q.Status != 0 {
			a = append(a, refName(m.catalog.Statuses, q.Status))
		}
		if q.Tracker != 0 {
			a = append(a, refName(m.catalog.Trackers, q.Tracker))
		}
		if q.Priority != 0 {
			a = append(a, refName(m.catalog.Priorities, q.Priority))
		}
	}
	if q.Titles {
		a = append(a, "仅标题")
	}
	if len(a) == 0 {
		return "全部可见工单"
	}
	return strings.Join(a, "  ·  ")
}

func (m *model) filters() {
	q := &m.query
	title("筛选条件")
	if q.Wiki {
		small("选项目后留空关键词，可浏览 Wiki 目录")
	}
	if !m.catalogDone {
		small("正在载入项目及字段…")
	} else if m.catalog.Partial {
		small("部分筛选项不可用")
	}
	pick("项目", &q.Project, m.catalog.Projects)
	if !q.Wiki {
		pick("状态", &q.Status, m.catalog.Statuses)
		pick("类型", &q.Tracker, m.catalog.Trackers)
		pick("优先级", &q.Priority, m.catalog.Priorities)
		v.Checkbox(&q.Mine, "仅指派给我")
	}
	v.Checkbox(&q.Titles, "仅在标题中搜索")
	small("精确编号和链接直接打开，忽略其他条件")
	row(func() {
		if v.Button("应用筛选").Clicked() {
			m.narrowed = true
			m.panel = ""
			m.run(false)
		}
		if secondary("重置") {
			*q = r.Query{Wiki: q.Wiki}
		}
		if secondary("保存预设") {
			m.panel = "预设"
		}
	})
}

func (m *model) saved() {
	title("本地预设")
	v.Paragraph(m.summary(m.query), 3).Color(accent).FillWidth()
	row(func() {
		v.TextField(&m.presetName, "预设名称", "输入新预设名称").Grow(1)
		name := strings.TrimSpace(m.presetName)
		action := "保存"
		if m.editing != 0 {
			action = "改名"
		}
		if v.Button(action).Disabled(name == "").Clicked() {
			if slices.ContainsFunc(m.presets, func(p store.Preset) bool { return p.Name == name }) {
				m.message = "名称已存在，请换一个名称"
			} else if m.editing > 0 {
				items := slices.Clone(m.presets)
				items[m.editing-1].Name = name
				m.save(items)
			} else {
				m.save(append(slices.Clone(m.presets), store.Preset{Name: name, Query: m.query}))
			}
		}
	})
	if m.editing > 0 {
		if secondary("取消改名") {
			m.presetName = ""
			m.editing = 0
		}
	}
	small("保存当前输入与筛选条件，点击名称重新查询")
	v.Scroll().Fill().Gap(10).Children(func() {
		for i, p := range m.presets {
			v.KeyInt(i + 1)
			v.Column().FillWidth().Background(white).Radius(7).Pad(10).Gap(6).Children(func() {
				row(func() {
					if v.Button(p.Name).Ghost().Grow(1).Clicked() {
						m.narrowed = true
						m.query = p.Query
						m.panel = ""
						m.run(false)
					}
					if secondary("改名") {
						m.editing = i + 1
						m.presetName = p.Name
						m.deleting = 0
					}
					if secondary("删除") {
						m.deleting = i + 1
					}
				})
				if m.deleting == i+1 {
					row(func() {
						if secondary("确认删除") {
							m.save(slices.Delete(slices.Clone(m.presets), i, i+1))
						}
						if secondary("取消") {
							m.deleting = 0
						}
					})
				}
				v.Paragraph(m.summary(p.Query), 3).FillWidth().FontSize(13).Muted()
			})
		}
	})
}
