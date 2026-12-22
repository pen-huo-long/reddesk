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

type filterOption struct {
	ID   int
	Name string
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

func refOptions(refs []r.Ref, extra ...filterOption) []filterOption {
	out := make([]filterOption, 0, len(extra)+len(refs))
	out = append(out, extra...)
	for _, x := range refs {
		out = append(out, filterOption{ID: x.ID, Name: x.Name})
	}
	return out
}

func optionName(id int, opts []filterOption) string {
	for _, o := range opts {
		if o.ID == id {
			return o.Name
		}
	}
	switch id {
	case -1:
		return "未关闭"
	case -2:
		return "已关闭"
	default:
		return fmt.Sprintf("#%d", id)
	}
}

func selectedLabel(ids []int, opts []filterOption) string {
	if len(ids) == 0 {
		return "不限"
	}
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, optionName(id, opts))
	}
	return strings.Join(parts, "、")
}

func toggleFilterID(selected *[]int, id int, statusMode bool) {
	if statusMode {
		if id < 0 {
			if slices.Contains(*selected, id) && len(*selected) == 1 {
				*selected = nil
			} else {
				*selected = []int{id}
			}
			return
		}
		var next []int
		removed := false
		for _, cur := range *selected {
			if cur < 0 {
				continue
			}
			if cur == id {
				removed = true
				continue
			}
			next = append(next, cur)
		}
		if !removed {
			next = append(next, id)
		}
		*selected = next
		return
	}
	if idx := slices.Index(*selected, id); idx >= 0 {
		*selected = slices.Delete(*selected, idx, idx+1)
		return
	}
	*selected = append(*selected, id)
}

func (m *model) multiPick(open *bool, label string, selected *[]int, options []filterOption, statusMode bool) {
	allOpts := slices.Clone(options)
	for _, id := range *selected {
		if !slices.ContainsFunc(allOpts, func(o filterOption) bool { return o.ID == id }) {
			allOpts = append(allOpts, filterOption{ID: id, Name: refName(nil, id)})
		}
	}
	var btn v.Box
	display := selectedLabel(*selected, allOpts)
	components.Row(func() {
		v.Text(label).Width(64).Shrink(0)
		btn = components.Hoverable(
			v.ButtonBase("选择"+label).Basis(0).Grow(1).Background(theme.White).Border(1, theme.Border).Radius(6).PadX(10).PadY(6),
			theme.Hover, theme.Press,
		).Children(func() {
			v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
				if len(*selected) == 0 {
					v.Text(display).Muted().Ellipsis().Grow(1)
				} else {
					v.Text(display).Color(theme.Accent).Bold().Ellipsis().Grow(1)
				}
				v.Text("▾").Muted().FontSize(12)
			})
		})
		if len(*selected) > 0 {
			btn = btn.Tooltip(display)
		}
		if btn.Clicked() {
			was := *open
			m.filterOpens = filterOpens{}
			*open = !was
			m.filterSearch = ""
		}
	})
	v.Popover(btn, open, v.PopoverSpec{MatchAnchorWidth: true, Width: 260, Align: v.Start, Instant: true}, func() {
		if len(allOpts) > 6 {
			v.TextField(&m.filterSearch, "过滤选项", "输入关键词…").FillWidth()
		}
		if len(*selected) > 0 {
			selectedIDs := slices.Clone(*selected)
			v.Column().FillWidth().Background(theme.Faint).Radius(6).Pad(6).Gap(4).Children(func() {
				components.Small("已选（点击取消）：")
				for i := 0; i < len(selectedIDs); i += 2 {
					v.Row().FillWidth().Gap(4).Children(func() {
						for j := i; j < min(i+2, len(selectedIDs)); j++ {
							id := selectedIDs[j]
							name := optionName(id, allOpts)
							chip := components.Hoverable(
								v.ButtonBase(name+" ×").Basis(0).Grow(1).Background(theme.Blue).Radius(5).PadX(6).PadY(3),
								theme.BlueHover, theme.Press,
							).Children(func() {
								v.Text(name + " ×").FontSize(12).Color(theme.Accent).Ellipsis()
							})
							if chip.Clicked() {
								toggleFilterID(selected, id, statusMode)
							}
						}
					})
				}
			})
		}
		term := strings.ToLower(strings.TrimSpace(m.filterSearch))
		v.Scroll().MaxHeight(220).FillWidth().AlwaysScrollbars().PadRight(8).Gap(2).Children(func() {
			shown := 0
			for _, opt := range allOpts {
				if term != "" && !strings.Contains(strings.ToLower(opt.Name), term) {
					continue
				}
				shown++
				v.KeyInt(opt.ID)
				checked := slices.Contains(*selected, opt.ID)
				bg := theme.White
				mark := "☐"
				if checked {
					bg = theme.Blue
					mark = "☑"
				}
				row := components.Hoverable(
					v.ButtonBase(opt.Name).FillWidth().PadX(8).PadY(5).Radius(6).Background(bg),
					theme.Blue, theme.BlueHover,
				).Children(func() {
					v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
						v.Text(mark).Color(theme.Accent)
						v.Text(opt.Name).Ellipsis().Grow(1)
					})
				})
				if row.Clicked() {
					toggleFilterID(selected, opt.ID, statusMode)
				}
			}
			if shown == 0 {
				components.Small("无匹配选项")
			}
		})
		components.Row(func() {
			if components.Hand(v.Button("清空").Ghost()).Clicked() {
				*selected = nil
			}
			v.Spacer()
			if components.Hand(v.Button("完成")).Clicked() {
				*open = false
			}
		})
	})
}

func updatedLabel(v string) string {
	switch v {
	case "1d":
		return "最近 24 小时"
	case "7d":
		return "最近 7 天"
	case "30d":
		return "最近 30 天"
	case "90d":
		return "最近 90 天"
	default:
		return "不限"
	}
}

func sortLabel(v string) string {
	return sortLabelWithQuery(v, false)
}

func sortLabelWithQuery(v string, hasText bool) string {
	switch v {
	case "updated_on:desc,id:desc":
		return "最近更新"
	case "created_on:desc,id:desc":
		return "最近创建"
	case "priority:desc,updated_on:desc":
		return "优先级最高"
	case "due_date:asc,id:desc":
		return "截止日期最早"
	case "id:desc":
		return "编号最新"
	default:
		if hasText {
			return "按相关度"
		}
		return "最近更新"
	}
}

func (m *model) summary(q r.Query) string {
	if q.IsDefaultTodo() {
		return "我的待办（指派给我 · 未关闭）"
	}
	var a []string
	if q.Text != "" {
		a = append(a, "“"+q.Text+"”")
	}
	joinRefs := func(ids []int, refs []r.Ref) {
		if len(ids) == 0 {
			return
		}
		var names []string
		for _, id := range ids {
			names = append(names, refName(refs, id))
		}
		a = append(a, strings.Join(names, "/"))
	}
	joinRefs(q.Projects, m.Catalog.Projects)
	if q.Wiki {
		a = append(a, "Wiki")
	} else {
		if q.Mine {
			a = append(a, "指派给我")
		}
		if q.Authored {
			a = append(a, "我创建的")
		}
		if q.Watched {
			a = append(a, "我关注的")
		}
		joinRefs(q.Statuses, m.Catalog.Statuses)
		joinRefs(q.Trackers, m.Catalog.Trackers)
		joinRefs(q.Priorities, m.Catalog.Priorities)
		joinRefs(q.Versions, m.ProjectCatalog.Versions)
		joinRefs(q.Categories, m.ProjectCatalog.Categories)
		joinRefs(q.Assignees, m.ProjectCatalog.Members)
		joinRefs(q.Authors, m.ProjectCatalog.Members)
		if q.Updated != "" {
			a = append(a, updatedLabel(q.Updated))
		}
		if q.Sort != "" {
			a = append(a, sortLabel(q.Sort))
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

func (m *model) selectedFilterChips(q *r.Query) {
	type chipItem struct {
		key    string
		label  string
		remove func()
	}
	var items []chipItem
	addMulti := func(prefix string, ptr *[]int, refs []r.Ref, statusMode bool) {
		for _, id := range slices.Clone(*ptr) {
			name := refName(refs, id)
			targetID := id
			items = append(items, chipItem{
				key:   fmt.Sprintf("%s:%d", prefix, targetID),
				label: fmt.Sprintf("%s：%s", prefix, name),
				remove: func() {
					toggleFilterID(ptr, targetID, statusMode)
				},
			})
		}
	}

	addMulti("项目", &q.Projects, m.Catalog.Projects, false)
	addMulti("状态", &q.Statuses, m.Catalog.Statuses, true)
	addMulti("类型", &q.Trackers, m.Catalog.Trackers, false)
	addMulti("优先级", &q.Priorities, m.Catalog.Priorities, false)
	addMulti("版本", &q.Versions, m.ProjectCatalog.Versions, false)
	addMulti("类别", &q.Categories, m.ProjectCatalog.Categories, false)
	addMulti("指派", &q.Assignees, m.ProjectCatalog.Members, false)
	addMulti("创建", &q.Authors, m.ProjectCatalog.Members, false)

	if q.Updated != "" {
		items = append(items, chipItem{
			key:    "updated",
			label:  "更新：" + updatedLabel(q.Updated),
			remove: func() { q.Updated = "" },
		})
	}
	if q.Sort != "" {
		items = append(items, chipItem{
			key:    "sort",
			label:  "排序：" + sortLabel(q.Sort),
			remove: func() { q.Sort = "" },
		})
	}
	if q.Mine {
		items = append(items, chipItem{key: "mine", label: "指派给我", remove: func() { q.Mine = false }})
	}
	if q.Authored {
		items = append(items, chipItem{key: "authored", label: "我创建的", remove: func() { q.Authored = false }})
	}
	if q.Watched {
		items = append(items, chipItem{key: "watched", label: "我关注的", remove: func() { q.Watched = false }})
	}
	if q.Titles {
		items = append(items, chipItem{key: "titles", label: "仅在标题中搜索", remove: func() { q.Titles = false }})
	}

	if len(items) == 0 {
		return
	}

	v.Column().FillWidth().Background(theme.White).Radius(8).Pad(8).Gap(6).Children(func() {
		components.Small("当前已选条件（点击可取消）：")
		for i := 0; i < len(items); i += 4 {
			v.Row().FillWidth().Gap(6).Children(func() {
				for j := i; j < min(i+4, len(items)); j++ {
					it := items[j]
					v.Key(it.key)
					chip := components.Hoverable(
						v.ButtonBase(it.label+" ×").Background(theme.Blue).Radius(6).PadX(8).PadY(4),
						theme.BlueHover, theme.Press,
					).Children(func() {
						v.Text(it.label + " ×").FontSize(12).Color(theme.Accent)
					})
					if chip.Clicked() {
						it.remove()
					}
				}
			})
		}
	})
}

func (m *model) filters() {
	q := &m.Query
	if len(q.Projects) == 1 && q.Projects[0] > 0 {
		m.LoadProjectOptions(q.Projects[0])
	} else {
		m.LoadProjectOptions(0)
		q.Versions = nil
		q.Categories = nil
		q.Assignees = nil
		q.Authors = nil
	}

	v.Column().FillWidth().Background(theme.Faint).Radius(10).Pad(14).Gap(10).Children(func() {
		components.Row(func() {
			components.Title("筛选条件")
			v.Spacer()
			if !m.CatalogDone {
				components.Small("正在载入项目及字段…")
			} else if m.Catalog.Partial {
				components.Small("部分筛选项不可用")
			}
		})

		m.selectedFilterChips(q)

		v.Scroll().MaxHeight(260).FillWidth().AlwaysScrollbars().PadRight(10).Gap(10).Children(func() {
			v.Row().FillWidth().Gap(16).Children(func() {
				v.Column().Basis(0).Grow(1).Gap(8).Children(func() {
					m.multiPick(&m.filterOpens.project, "项目", &q.Projects, refOptions(m.Catalog.Projects), false)
					m.multiPick(&m.filterOpens.status, "状态", &q.Statuses, refOptions(m.Catalog.Statuses, filterOption{ID: -1, Name: "未关闭"}, filterOption{ID: -2, Name: "已关闭"}), true)
					m.multiPick(&m.filterOpens.tracker, "类型", &q.Trackers, refOptions(m.Catalog.Trackers), false)
					m.multiPick(&m.filterOpens.priority, "优先级", &q.Priorities, refOptions(m.Catalog.Priorities), false)
				})
				v.Column().Basis(0).Grow(1).Gap(8).Children(func() {
					components.Row(func() {
						v.Text("更新时间").Width(64).Shrink(0)
						v.Select(&q.Updated, []string{"", "1d", "7d", "30d", "90d"}, updatedLabel).Basis(0).Grow(1)
					})
					components.Row(func() {
						v.Text("排序").Width(64).Shrink(0)
						hasText := strings.TrimSpace(q.Text) != ""
						v.Select(&q.Sort, []string{"", "updated_on:desc,id:desc", "created_on:desc,id:desc", "priority:desc,updated_on:desc", "due_date:asc,id:desc", "id:desc"}, func(s string) string {
							return sortLabelWithQuery(s, hasText)
						}).Basis(0).Grow(1)
					})
					if len(q.Projects) == 1 && m.ProjectCatalogID == q.Projects[0] {
						if len(m.ProjectCatalog.Versions) > 0 {
							m.multiPick(&m.filterOpens.version, "目标版本", &q.Versions, refOptions(m.ProjectCatalog.Versions), false)
						}
						if len(m.ProjectCatalog.Categories) > 0 {
							m.multiPick(&m.filterOpens.category, "类别", &q.Categories, refOptions(m.ProjectCatalog.Categories), false)
						}
						if len(m.ProjectCatalog.Members) > 0 {
							m.multiPick(&m.filterOpens.assignee, "指派给", &q.Assignees, refOptions(m.ProjectCatalog.Members), false)
							m.multiPick(&m.filterOpens.author, "创建者", &q.Authors, refOptions(m.ProjectCatalog.Members), false)
						}
					}
				})
			})
			v.Row().FillWidth().Gap(16).Children(func() {
				v.Checkbox(&q.Mine, "指派给我")
				v.Checkbox(&q.Authored, "我创建的")
				v.Checkbox(&q.Watched, "我关注的")
				v.Checkbox(&q.Titles, "仅在标题中搜索")
			})
			components.Small("精确编号和链接直接打开对应标签页，忽略其他条件")
		})

		components.Row(func() {
			if components.Hand(v.Button("应用筛选")).Clicked() {
				m.filterOpens = filterOpens{}
				m.searchPanel = ""
				m.RunSearch("all", false)
			}
			if components.Secondary("重置") {
				m.filterOpens = filterOpens{}
				*q = r.Query{}
			}
			if components.Secondary("保存预设") {
				m.filterOpens = filterOpens{}
				m.searchPanel = "预设"
			}
		})
	})
}
