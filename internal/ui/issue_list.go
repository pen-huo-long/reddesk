package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

var defaultIssueListSorts = []string{
	"",
	"id:desc",
	"id:asc",
	"updated_on:desc,id:desc",
	"created_on:desc,id:desc",
	"created_on:asc,id:asc",
	"priority:desc,updated_on:desc",
	"due_date:asc,id:desc",
	"status:asc,id:desc",
	"done_ratio:desc,id:desc",
}

func issueListSortLabel(s string) string {
	switch s {
	case "":
		return "默认排序"
	case "id:desc":
		return "编号降序"
	case "id:asc":
		return "编号升序"
	case "updated_on:desc,id:desc":
		return "最近更新"
	case "created_on:desc,id:desc":
		return "最近创建"
	case "created_on:asc,id:asc":
		return "最早创建"
	case "priority:desc,updated_on:desc":
		return "优先级最高"
	case "due_date:asc,id:desc":
		return "截止日期最早"
	case "status:asc,id:desc":
		return "状态升序"
	case "done_ratio:desc,id:desc":
		return "完成度最高"
	default:
		return s
	}
}

func (m *model) issueListProjectName(slug string) string {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return "全部项目"
	}
	for _, p := range m.Catalog.Projects {
		if (p.Identifier != "" && strings.EqualFold(p.Identifier, slug)) || strconv.Itoa(p.ID) == slug {
			if strings.TrimSpace(p.Name) != "" {
				return strings.TrimSpace(p.Name)
			}
		}
	}
	return slug
}

func (m *model) issueListView(t *workbench.Tab) {
	if t == nil {
		return
	}
	st := m.viewState(t.Key)
	if !st.listFilterInited {
		st.listFilterInited = true
		st.listFilterOpen = true
	}
	if st.listScrollY == nil {
		st.listScrollY = make(map[string]float32)
	}
	if st.listPendingY == nil {
		st.listPendingY = make(map[string]float32)
	}

	meta := m.IssueListMetaFor(t.ListDraft.ProjectSlug)
	webURL := m.TabWebURL(t)

	v.Column().Fill().PadX(24).PadY(18).Gap(10).Children(func() {
		// 1. 顶部工具栏
		components.Row(func() {
			v.Text("问题").FontSize(20).Bold()
			m.issueListProjectPicker(t, st)
			if len(meta.Queries) > 0 {
				m.issueListQuerySelect(t, meta.Queries)
			}
			v.Spacer()
			if detailIconAction(titlePlusIcon, "新建列表", false).Clicked() {
				m.navigateToIssueList(r.DefaultIssueListSpec(t.ListDraft.ProjectSlug), "", true)
			}
			if detailIconAction(detailRefreshIcon, "刷新", t.ListBucket.Busy).Clicked() {
				m.LoadIssueList(t.Key, false)
			}
			if webURL != "" {
				m.externalLinkIconAction(webURL, nil)
			}
		})

		if m.Message != "" {
			components.Row(func() {
				v.Wrap(m.Message).Grow(1).Color(theme.Accent)
				if components.Hand(v.Button("×").Ghost()).Clicked() {
					m.Message = ""
				}
			})
		}

		// 2. 可折叠过滤器面板
		m.issueListFilterPanel(t, st, meta)

		// 3. 结果计数与列表内过滤
		components.Row(func() {
			b := &t.ListBucket
			if b.Busy {
				components.Small("正在向服务器查询…")
			} else if t.ListLoaded {
				components.Small(fmt.Sprintf("已载入 %d 项 · 已查 %d / %d", len(b.Rows), b.Offset, b.Total))
			} else {
				components.Small("准备查询…")
			}
			if t.ListLocal != "" {
				rows := b.FilteredRows(t.ListLocal)
				components.Small(fmt.Sprintf(" · 本地匹配 %d / %d", len(rows), len(b.Rows)))
			}
			v.Spacer()
			v.TextField(&t.ListLocal, "列表内过滤", "在已载入结果中过滤…").Width(240)
		})

		// 4. 问题列表正文
		m.issueListResults(t, st)
	})
}

func (m *model) issueListProjectPicker(t *workbench.Tab, st *tabViewState) {
	label := m.issueListProjectName(t.ListDraft.ProjectSlug)
	btn := components.Hoverable(
		v.ButtonBase("切换项目").Background(theme.Faint).Border(1, theme.Border).Radius(6).PadX(10).PadY(5),
		theme.Hover, theme.Press,
	).Children(func() {
		v.Row().Items(v.Center).Gap(6).Children(func() {
			v.Text(label).FontSize(13).Bold().Color(theme.Accent)
			v.Text("▾").FontSize(12).Muted()
		})
	})
	if btn.Clicked() {
		st.listProjectPickOpen = !st.listProjectPickOpen
		st.listProjectPickSearch = ""
	}
	v.Popover(btn, &st.listProjectPickOpen, v.PopoverSpec{Width: 260, Align: v.Start, Instant: true}, func() {
		if len(m.Catalog.Projects) > 6 {
			v.TextField(&st.listProjectPickSearch, "过滤项目", "输入项目名称…").FillWidth()
		}
		term := strings.ToLower(strings.TrimSpace(st.listProjectPickSearch))
		v.Scroll().MaxHeight(240).FillWidth().AlwaysScrollbars().PadRight(8).Gap(2).Children(func() {
			allSelected := strings.TrimSpace(t.ListDraft.ProjectSlug) == ""
			allBg := theme.White
			if allSelected {
				allBg = theme.Blue
			}
			allRow := components.Hoverable(
				v.ButtonBase("全部项目").FillWidth().PadX(8).PadY(5).Radius(6).Background(allBg),
				theme.Blue, theme.BlueHover,
			).Children(func() {
				v.Row().FillWidth().Items(v.Center).Children(func() {
					v.Text("全部项目").Grow(1)
					if allSelected {
						v.Text("✓").Color(theme.Accent)
					}
				})
			})
			if allRow.Clicked() {
				st.listProjectPickOpen = false
				if !allSelected {
					t.ListDraft.ProjectSlug = ""
					m.ApplyIssueList(t.Key, t.ListDraft)
				}
			}
			for _, p := range m.Catalog.Projects {
				slug := strings.TrimSpace(p.Identifier)
				if slug == "" {
					slug = strconv.Itoa(p.ID)
				}
				if term != "" && !strings.Contains(strings.ToLower(p.Name), term) && !strings.Contains(strings.ToLower(slug), term) {
					continue
				}
				v.Key("list-proj/" + slug)
				selected := strings.EqualFold(strings.TrimSpace(t.ListDraft.ProjectSlug), slug) ||
					strings.TrimSpace(t.ListDraft.ProjectSlug) == strconv.Itoa(p.ID)
				bg := theme.White
				if selected {
					bg = theme.Blue
				}
				row := components.Hoverable(
					v.ButtonBase(p.Name).FillWidth().PadX(8).PadY(5).Radius(6).Background(bg),
					theme.Blue, theme.BlueHover,
				).Children(func() {
					v.Row().FillWidth().Items(v.Center).Children(func() {
						v.Text(p.Name).Ellipsis().Grow(1)
						if selected {
							v.Text("✓").Color(theme.Accent)
						}
					})
				})
				if row.Clicked() {
					st.listProjectPickOpen = false
					if !selected {
						t.ListDraft.ProjectSlug = slug
						m.ApplyIssueList(t.Key, t.ListDraft)
					}
				}
			}
		})
	})
}

func (m *model) issueListQuerySelect(t *workbench.Tab, queries []r.SavedQuery) {
	opts := make([]string, 0, len(queries)+1)
	labels := make(map[string]string, len(queries)+1)
	opts = append(opts, "0")
	labels["0"] = "自定义筛选"
	for _, q := range queries {
		idStr := strconv.Itoa(q.ID)
		opts = append(opts, idStr)
		labels[idStr] = q.Name
	}
	cur := strconv.Itoa(t.ListDraft.QueryID)
	if !slices.Contains(opts, cur) && t.ListDraft.QueryID > 0 {
		opts = append(opts, cur)
		labels[cur] = fmt.Sprintf("查询 #%d", t.ListDraft.QueryID)
	}
	prev := cur
	v.Select(&cur, opts, func(val string) string {
		if n, ok := labels[val]; ok {
			return n
		}
		return val
	}).Width(180)
	if cur != prev {
		qid, _ := strconv.Atoi(cur)
		t.ListDraft.QueryID = qid
		if qid > 0 {
			t.ListDraft.Filters = nil
		} else {
			t.ListDraft.Filters = r.DefaultIssueListSpec(t.ListDraft.ProjectSlug).Filters
		}
		m.ApplyIssueList(t.Key, t.ListDraft)
	}
}

func (m *model) issueListFilterPanel(t *workbench.Tab, st *tabViewState, meta r.IssueListMeta) {
	enabledCount := 0
	for _, f := range t.ListDraft.Filters {
		if f.Enabled {
			enabledCount++
		}
	}

	v.Column().FillWidth().Background(theme.Faint).Radius(10).Pad(12).Gap(8).Children(func() {
		components.Row(func() {
			arrow := "▸"
			if st.listFilterOpen {
				arrow = "▾"
			}
			toggle := components.Hoverable(
				v.ButtonBase("展开或收起过滤器").Radius(6).PadX(8).PadY(4).Background(theme.Faint),
				theme.Hover, theme.Press,
			).Children(func() {
				v.Row().Items(v.Center).Gap(6).Children(func() {
					v.Text(arrow + " 过滤器").FontSize(13).Bold()
					if enabledCount > 0 {
						v.Text(fmt.Sprintf("(%d)", enabledCount)).FontSize(12).Color(theme.Accent).Bold()
					}
				})
			})
			if toggle.Clicked() {
				st.listFilterOpen = !st.listFilterOpen
			}
			if t.ListSpec.HasWebCols {
				components.Small("原链接含自定义列/分组，可在浏览器查看完整表格")
			}
			v.Spacer()
			m.issueListAddFilterButton(t, st, meta)
		})

		if !st.listFilterOpen {
			return
		}

		if len(t.ListDraft.Filters) == 0 {
			components.Small("当前无筛选条件，将查询全部状态工单")
		} else {
			removeIdx := -1
			v.Scroll().MaxHeight(220).FillWidth().AlwaysScrollbars().PadRight(8).Gap(6).Children(func() {
				for i := range t.ListDraft.Filters {
					v.Key("flt/" + t.ListDraft.Filters[i].Field)
					if m.issueListFilterRow(t, st, meta, &t.ListDraft.Filters[i]) {
						removeIdx = i
					}
				}
			})
			if removeIdx >= 0 && removeIdx < len(t.ListDraft.Filters) {
				removedField := t.ListDraft.Filters[removeIdx].Field
				t.ListDraft.Filters = slices.Delete(t.ListDraft.Filters, removeIdx, removeIdx+1)
				if st.listValuePickField == removedField {
					st.listValuePickOpen = false
					st.listValuePickField = ""
				}
			}
		}

		components.Row(func() {
			if components.Hand(v.Button("应用")).Clicked() {
				st.listValuePickOpen = false
				m.ApplyIssueList(t.Key, t.ListDraft)
			}
			if components.Secondary("清除") {
				st.listValuePickOpen = false
				st.listValuePickField = ""
				t.ListDraft = r.DefaultIssueListSpec(t.ListDraft.ProjectSlug)
				m.ApplyIssueList(t.Key, t.ListDraft)
			}
			sortOpts := slices.Clone(defaultIssueListSorts)
			if s := strings.TrimSpace(t.ListDraft.Sort); s != "" && !slices.Contains(sortOpts, s) {
				sortOpts = append(sortOpts, s)
			}
			v.Text("排序").FontSize(13).Muted()
			v.Select(&t.ListDraft.Sort, sortOpts, issueListSortLabel).Width(150)
			if !meta.FromHTML {
				components.Small("使用标准筛选项")
			}
		})
	})
}

func (m *model) issueListAddFilterButton(t *workbench.Tab, st *tabViewState, meta r.IssueListMeta) {
	btn := components.Hand(v.Button("+ 增加过滤器").Outline().Height(28).PadX(10))
	if btn.Clicked() {
		st.listAddFilterOpen = !st.listAddFilterOpen
		st.listAddFilterSearch = ""
	}
	v.Popover(btn, &st.listAddFilterOpen, v.PopoverSpec{Width: 280, Align: v.End, Instant: true}, func() {
		v.TextField(&st.listAddFilterSearch, "搜索过滤器", "输入字段名称…").FillWidth()
		term := strings.ToLower(strings.TrimSpace(st.listAddFilterSearch))
		existing := make(map[string]bool, len(t.ListDraft.Filters))
		for _, f := range t.ListDraft.Filters {
			existing[f.Field] = true
		}
		v.Scroll().MaxHeight(260).FillWidth().AlwaysScrollbars().PadRight(8).Gap(2).Children(func() {
			shown := 0
			lastGroup := ""
			for _, field := range meta.FilterOrder {
				if existing[field] {
					continue
				}
				def := meta.Filters[field]
				name := strings.TrimSpace(def.Name)
				if name == "" {
					name = field
				}
				if term != "" && !strings.Contains(strings.ToLower(name), term) &&
					!strings.Contains(strings.ToLower(field), term) &&
					!strings.Contains(strings.ToLower(def.GroupName), term) {
					continue
				}
				if def.GroupName != "" && def.GroupName != lastGroup {
					lastGroup = def.GroupName
					components.Small(def.GroupName)
				}
				shown++
				v.Key("add-flt/" + field)
				row := components.Hoverable(
					v.ButtonBase(name).FillWidth().PadX(8).PadY(5).Radius(6).Background(theme.White),
					theme.Blue, theme.BlueHover,
				).Children(func() {
					v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
						v.Text(name).Ellipsis().Grow(1)
						if def.Type != "" {
							v.Text(def.Type).FontSize(11).Muted().Shrink(0)
						}
					})
				})
				if row.Clicked() {
					st.listAddFilterOpen = false
					st.listFilterOpen = true
					t.ListDraft.Filters = append(t.ListDraft.Filters, r.IssueListFilter{
						Field:   field,
						Op:      r.DefaultOperatorForType(def.Type),
						Enabled: true,
					})
					if def.Remote && len(def.Values) == 0 {
						m.EnsureFilterValues(t.ListDraft.ProjectSlug, field)
					}
				}
			}
			if shown == 0 {
				components.Small("没有可添加的过滤器")
			}
		})
	})
}

func (m *model) issueListFilterRow(t *workbench.Tab, st *tabViewState, meta r.IssueListMeta, f *r.IssueListFilter) bool {
	def, hasDef := meta.Filters[f.Field]
	fieldLabel := strings.TrimSpace(def.Name)
	if fieldLabel == "" {
		fieldLabel = f.Field
	}
	fieldType := def.Type
	if !hasDef {
		if f.Field == "status_id" {
			fieldType = "list_status"
		} else if f.Field == "issue_id" {
			fieldType = "integer"
		} else {
			fieldType = "string"
		}
	}
	ops := slices.Clone(meta.OperatorsForType(fieldType))
	if f.Op != "" && !slices.Contains(ops, f.Op) {
		ops = append(ops, f.Op)
	}
	if f.Op == "" && len(ops) > 0 {
		f.Op = ops[0]
	}

	removed := false
	components.Row(func() {
		v.Checkbox(&f.Enabled, "")
		v.Text(fieldLabel).Width(120).Ellipsis().EllipsisTooltip(true).Shrink(0)
		v.Select(&f.Op, ops, meta.OperatorLabel).Width(130)

		slots := r.OperatorNeedsValues(f.Op)
		if slots > 0 {
			m.issueListFilterValueControl(t, st, def, fieldType, slots, f)
		} else {
			v.Spacer()
		}

		if components.Hand(v.Button("×").Ghost().Tooltip("移除此条件")).Clicked() {
			removed = true
		}
	})
	return removed
}

func isListFilterType(typ string) bool {
	switch typ {
	case "list", "list_status", "list_optional", "list_with_history", "list_subprojects", "list_optional_with_history":
		return true
	default:
		return false
	}
}

func isDateFilterType(typ string) bool {
	return typ == "date" || typ == "date_past"
}

func isDaysOperator(op string) bool {
	switch op {
	case "<t+", ">t+", "><t+", "t+", ">t-", "<t-", "><t-", "t-":
		return true
	default:
		return false
	}
}

func (m *model) issueListFilterValueControl(t *workbench.Tab, st *tabViewState, def r.FilterDef, fieldType string, slots int, f *r.IssueListFilter) {
	if isListFilterType(fieldType) {
		if def.Remote && len(def.Values) == 0 {
			m.EnsureFilterValues(t.ListDraft.ProjectSlug, f.Field)
		}
		if len(def.Values) > 0 {
			m.issueListMultiValuePick(st, f, def.Values)
			return
		}
	}

	if isDateFilterType(fieldType) {
		if isDaysOperator(f.Op) {
			if slots == 2 {
				ensureSlots(&f.Values, 2)
				v.TextField(&f.Values[0], f.Field+" 起始天数", "天").Width(84)
				v.Text("～").Muted()
				v.TextField(&f.Values[1], f.Field+" 结束天数", "天").Width(84)
				components.Small("天")
				v.Spacer()
				return
			}
			ensureSlots(&f.Values, 1)
			v.TextField(&f.Values[0], f.Field+" 天数", "天数").Width(100)
			components.Small("天")
			v.Spacer()
			return
		}
		if slots == 2 {
			ensureSlots(&f.Values, 2)
			v.Row().Basis(0).Grow(1).Gap(6).Items(v.Center).Children(func() {
				v.Row().Basis(0).Grow(1).Children(func() {
					m.datePicker("list-dt/"+t.Key+"/"+f.Field+"/0", "选择开始日期", &f.Values[0], "开始日期", true, false)
				})
				v.Text("～").Muted()
				v.Row().Basis(0).Grow(1).Children(func() {
					m.datePicker("list-dt/"+t.Key+"/"+f.Field+"/1", "选择结束日期", &f.Values[1], "结束日期", true, false)
				})
			})
			return
		}
		ensureSlots(&f.Values, 1)
		v.Row().Basis(0).Grow(1).Children(func() {
			m.datePicker("list-dt/"+t.Key+"/"+f.Field+"/0", "选择日期", &f.Values[0], "选择日期", true, false)
		})
		return
	}

	if slots == 2 {
		ensureSlots(&f.Values, 2)
		f0 := v.TextField(&f.Values[0], f.Field+" 最小值", "起始值").Basis(0).Grow(1)
		v.Text("～").Muted()
		f1 := v.TextField(&f.Values[1], f.Field+" 最大值", "结束值").Basis(0).Grow(1)
		if f0.Submitted() || f1.Submitted() {
			m.ApplyIssueList(t.Key, t.ListDraft)
		}
		return
	}

	ensureSlots(&f.Values, 1)
	ph := "输入过滤值…"
	if f.Field == "issue_id" {
		ph = "如 1001,1002"
	} else if def.Remote && len(def.Values) == 0 {
		ph = "正在载入选项，也可直接输入值…"
	}
	tf := v.TextField(&f.Values[0], f.Field+" 值", ph).Basis(0).Grow(1)
	if tf.Submitted() {
		m.ApplyIssueList(t.Key, t.ListDraft)
	}
}

func ensureSlots(vals *[]string, n int) {
	if len(*vals) < n {
		next := make([]string, n)
		copy(next, *vals)
		*vals = next
	}
}

func (m *model) issueListMultiValuePick(st *tabViewState, f *r.IssueListFilter, opts []r.FilterOption) {
	labelByVal := make(map[string]string, len(opts))
	for _, o := range opts {
		labelByVal[o.Value] = o.Label
	}
	display := "请选择…"
	hasVal := false
	if len(f.Values) > 0 {
		var parts []string
		for _, val := range f.Values {
			if strings.TrimSpace(val) == "" {
				continue
			}
			if lbl, ok := labelByVal[val]; ok && lbl != "" {
				parts = append(parts, lbl)
			} else {
				parts = append(parts, val)
			}
		}
		if len(parts) > 0 {
			hasVal = true
			display = strings.Join(parts, "、")
		}
	}

	btn := components.Hoverable(
		v.ButtonBase("选择"+f.Field+"值").Basis(0).Grow(1).Background(theme.White).Border(1, theme.Border).Radius(6).PadX(10).PadY(5),
		theme.Hover, theme.Press,
	).Children(func() {
		v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
			if hasVal {
				v.Text(display).Color(theme.Accent).Bold().Ellipsis().EllipsisTooltip(true).Grow(1)
			} else {
				v.Text(display).Muted().Ellipsis().Grow(1)
			}
			v.Text("▾").Muted().FontSize(12)
		})
	})
	if btn.Clicked() {
		if st.listValuePickField == f.Field && st.listValuePickOpen {
			st.listValuePickOpen = false
		} else {
			st.listValuePickField = f.Field
			st.listValuePickOpen = true
			st.listValuePickSearch = ""
		}
	}
	if st.listValuePickField != f.Field || !st.listValuePickOpen {
		return
	}
	v.Popover(btn, &st.listValuePickOpen, v.PopoverSpec{MatchAnchorWidth: true, Width: 260, Align: v.Start, Instant: true}, func() {
		if len(opts) > 6 {
			v.TextField(&st.listValuePickSearch, "过滤选项", "输入关键词…").FillWidth()
		}
		term := strings.ToLower(strings.TrimSpace(st.listValuePickSearch))
		v.Scroll().MaxHeight(220).FillWidth().AlwaysScrollbars().PadRight(8).Gap(2).Children(func() {
			shown := 0
			for _, opt := range opts {
				if term != "" && !strings.Contains(strings.ToLower(opt.Label), term) && !strings.Contains(strings.ToLower(opt.Value), term) {
					continue
				}
				shown++
				v.Key("flt-opt/" + opt.Value)
				checked := slices.Contains(f.Values, opt.Value)
				bg := theme.White
				mark := "☐"
				if checked {
					bg = theme.Blue
					mark = "☑"
				}
				row := components.Hoverable(
					v.ButtonBase(opt.Label).FillWidth().PadX(8).PadY(5).Radius(6).Background(bg),
					theme.Blue, theme.BlueHover,
				).Children(func() {
					v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
						v.Text(mark).Color(theme.Accent)
						v.Text(opt.Label).Ellipsis().Grow(1)
					})
				})
				if row.Clicked() {
					if idx := slices.Index(f.Values, opt.Value); idx >= 0 {
						f.Values = slices.Delete(f.Values, idx, idx+1)
					} else {
						f.Values = append(f.Values, opt.Value)
					}
				}
			}
			if shown == 0 {
				components.Small("无匹配选项")
			}
		})
		components.Row(func() {
			if components.Hand(v.Button("清空").Ghost()).Clicked() {
				f.Values = nil
			}
			v.Spacer()
			if components.Hand(v.Button("完成")).Clicked() {
				st.listValuePickOpen = false
			}
		})
	})
}

func (m *model) issueListResults(t *workbench.Tab, st *tabViewState) {
	b := &t.ListBucket
	if b.Err != "" {
		components.Row(func() {
			v.Wrap(b.Err).Grow(1).Color(theme.Warn)
			if components.Secondary("重试") {
				m.LoadIssueList(t.Key, b.Offset > 0)
			}
		})
	}
	rows := b.FilteredRows(t.ListLocal)
	if len(rows) == 0 {
		v.Key("list-empty/" + t.Key)
		v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12).Gap(8).Children(func() {
			if t.ListLoaded && !b.Busy && b.Err == "" {
				if b.More {
					components.Small("本页没有匹配项，继续加载可查看更多")
				} else {
					components.Small("没有符合当前条件的问题")
				}
			}
			if b.More {
				if components.Hand(v.Button("加载下一页").Outline().Disabled(b.Busy).FillWidth()).Clicked() {
					m.LoadIssueList(t.Key, true)
				}
			}
		})
		return
	}

	if st.listVer != b.ListVersion || st.listLocal != t.ListLocal {
		st.listState = v.ListState{NoTypeahead: true}
		st.listVer = b.ListVersion
		st.listLocal = t.ListLocal
		if _, hasPending := st.listPendingY["list"]; !hasPending {
			st.listPendingY["list"] = 0
			st.listScrollY["list"] = 0
		}
	} else {
		st.listState.NoTypeahead = true
	}

	layout := measureIssueRowLayout(rows)
	totalItems := len(rows)
	if b.More {
		totalItems++
	}
	v.Key("list-scroll/" + t.Key)
	listBox := v.List(&st.listState, totalItems, func(lr v.ListRow) {
		lr.Element.FillWidth().PadBottom(8)
		if lr.Index < len(rows) {
			m.issueRowCard(rows[lr.Index], theme.Faint, layout)
			return
		}
		if components.Hand(v.Button("加载下一页").Outline().Disabled(b.Busy).FillWidth()).Clicked() {
			m.LoadIssueList(t.Key, true)
		}
	}).Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12)
	bindScrollOffset(listBox, st.listScrollY, st.listPendingY, "list", !b.Busy)
}
