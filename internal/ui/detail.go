package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

func date(s string) string {
	if t, e := time.Parse(time.RFC3339, s); e == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	return s
}

func value(x any) string {
	if x == nil {
		return "—"
	}
	if a, ok := x.([]any); ok {
		var parts []string
		for _, el := range a {
			parts = append(parts, value(el))
		}
		return value(strings.Join(parts, "、"))
	}
	if s := fmt.Sprint(x); s != "" {
		return s
	}
	return "—"
}

func hours(x *float64) string {
	if x == nil {
		return "—"
	}
	return fmt.Sprintf("%g h", *x)
}

func attr(k string, x any) {
	v.Row().FillWidth().Gap(10).Children(func() {
		v.Wrap(k).Width(118).Shrink(0).FontSize(13).Muted()
		v.Wrap(value(x)).Basis(0).Grow(1)
	})
}

func pair(k string, x any, l string, y any) {
	v.Row().FillWidth().Gap(12).Children(func() {
		v.Column().Basis(0).Grow(1).Children(func() { attr(k, x) })
		v.Column().Basis(0).Grow(1).Children(func() { attr(l, y) })
	})
}

func names(refs []r.Ref) string {
	var list []string
	for _, x := range refs {
		list = append(list, x.Name)
	}
	return strings.Join(list, "、")
}

func body(s string) { v.Wrap(value(s)).FillWidth() }

func relationLabel(kind string) string {
	switch kind {
	case "relates":
		return "相关"
	case "duplicates":
		return "重复"
	case "duplicated":
		return "被重复"
	case "blocks":
		return "阻塞"
	case "blocked":
		return "被阻塞"
	case "precedes":
		return "前置"
	case "follows":
		return "后续"
	case "copied_to":
		return "复制到"
	case "copied_from":
		return "复制自"
	default:
		if kind == "" {
			return "相关"
		}
		return kind
	}
}

func nonempty(ss ...string) []string {
	return slices.DeleteFunc(ss, func(s string) bool { return s == "" })
}

func isBranchFieldName(name string) bool {
	return strings.TrimSpace(name) == "分支名称"
}

func isMultiAssigneeFieldName(name string) bool {
	s := strings.TrimSpace(name)
	return s == "指派给(多人)" || s == "指派给（多人）"
}

func (m *model) formatMultiAssigneeValue(x *r.Issue, raw any) string {
	var items []string
	switch v := raw.(type) {
	case nil:
		return ""
	case []any:
		for _, el := range v {
			if s := strings.TrimSpace(fmt.Sprint(el)); s != "" {
				items = append(items, s)
			}
		}
	case []string:
		for _, s := range v {
			if t := strings.TrimSpace(s); t != "" {
				items = append(items, t)
			}
		}
	default:
		if s := strings.TrimSpace(fmt.Sprint(v)); s != "" {
			for _, part := range strings.Split(strings.NewReplacer("、", ",", "，", ",").Replace(s), ",") {
				if t := strings.TrimSpace(part); t != "" {
					items = append(items, t)
				}
			}
		}
	}
	if len(items) == 0 {
		return ""
	}
	known := make(map[int]string)
	if x != nil {
		if x.Assignee.ID > 0 && x.Assignee.Name != "" {
			known[x.Assignee.ID] = x.Assignee.Name
		}
		if x.Author.ID > 0 && x.Author.Name != "" {
			known[x.Author.ID] = x.Author.Name
		}
		for _, w := range x.Watchers {
			if w.ID > 0 && w.Name != "" {
				known[w.ID] = w.Name
			}
		}
		for _, j := range x.Journals {
			if j.User.ID > 0 && j.User.Name != "" {
				known[j.User.ID] = j.User.Name
			}
		}
	}
	resolved := make([]string, 0, len(items))
	for _, it := range items {
		if id, err := strconv.Atoi(it); err == nil && id > 0 {
			name := m.resolveAssigneeName(id, known[id])
			if name != "" && name != fmt.Sprintf("#%d", id) {
				resolved = append(resolved, name)
				continue
			}
		}
		resolved = append(resolved, it)
	}
	return strings.Join(resolved, "、")
}

func (m *model) richContextFor(tab *workbench.Tab) richContext {
	baseURL := m.Base
	if c := m.MediaClient(); c != nil {
		baseURL = c.Base()
	}
	proj := ""
	if tab != nil {
		if tab.Wiki.Title != "" || tab.Kind == workbench.TabWiki {
			proj = tab.Row.Project
		} else if tab.Issue.Project.ID > 0 {
			for _, p := range m.Catalog.Projects {
				if p.ID == tab.Issue.Project.ID && p.Identifier != "" {
					proj = p.Identifier
					break
				}
			}
			if proj == "" {
				proj = strconv.Itoa(tab.Issue.Project.ID)
			}
		}
	}
	return richContext{
		baseURL:       baseURL,
		project:       proj,
		allowMarkdown: enableMarkdownSyntax,
		issueRefs:     m.IssueRefs,
		issueRefVer:   m.IssueRefVer,
	}
}

func (m *model) bindTabScroll(area v.Box, state *tabViewState, key string, loaded bool) {
	if state.scrollOffset == nil {
		state.scrollOffset = make(map[string]float32)
	}
	pending := map[string]float32{}
	if state.hasPending && state.pendingSubTab == key {
		pending[key] = state.pendingScroll
	}
	bindScrollOffset(area, state.scrollOffset, pending, key, loaded)
	if state.hasPending && state.pendingSubTab == key {
		if _, stillPending := pending[key]; !stillPending {
			state.hasPending = false
			state.pendingSubTab = ""
			state.pendingScroll = 0
		}
	}
}

func formatSpentText(spent, total *float64) string {
	base := hours(spent)
	if total != nil && (spent == nil || *total != *spent) {
		return fmt.Sprintf("%s（合计 %s）", base, hours(total))
	}
	return base
}

func (m *model) contentView(tab *workbench.Tab) {
	if tab == nil {
		return
	}
	state := m.viewState(tab.Key)
	if state.read.ctx != tab.DetailContext {
		state.read = reading{ctx: tab.DetailContext, docs: make(map[string]*richDocument), previews: make(map[int]*preview), slots: make(chan struct{}, 2)}
	}
	v.Column().Fill().PadX(28).PadY(16).Gap(12).Children(func() {
		components.Row(func() {
			breadcrumb := "Redmine"
			if x := tab.Issue; x.ID != 0 {
				breadcrumb = fmt.Sprintf("%s    /    %s    #%d", x.Project.Name, x.Tracker.Name, x.ID)
				if x.Private {
					breadcrumb += "    私有"
				}
			} else if tab.Kind == workbench.TabIssue && tab.Row.ID > 0 {
				breadcrumb = fmt.Sprintf("#%d", tab.Row.ID)
			}
			if tab.Wiki.Title != "" {
				breadcrumb = "Wiki    /    " + tab.Row.Project + " / " + tab.Wiki.Title
			} else if tab.Kind == workbench.TabWiki {
				breadcrumb = "Wiki    /    " + tab.Row.Project + " / " + tab.Row.Wiki
			}
			v.Text(breadcrumb).Color(theme.Accent).Bold().Ellipsis().Grow(1)
			if components.Hand(v.Button("刷新").Ghost().Disabled(tab.Loading)).Clicked() {
				m.ReloadTab(tab.Key)
			}
			if target := m.TabWebURL(tab); target != "" {
				if components.Secondary("浏览器打开") {
					m.openExternal(target)
				}
			}
			if tab.Issue.ID > 0 {
				editOpen := m.EditDraft(tab.Issue.ID).Open
				editBtn := components.LabelButton("编辑", "编辑工单")
				if editOpen {
					editBtn = editBtn.Primary()
				} else {
					editBtn = editBtn.Outline()
				}
				if components.Hand(editBtn).Clicked() {
					if editOpen {
						m.HideIssueEdit(tab.Issue.ID)
					} else {
						m.CloseTimeEntry(tab.Issue.ID)
						m.OpenIssueEdit(tab.Issue)
					}
				}
				timeOpen := m.TimeDraft(tab.Issue.ID).Open
				timeBtn := components.LabelButton("登记工时", "登记工时")
				if timeOpen {
					timeBtn = timeBtn.Primary()
				} else {
					timeBtn = timeBtn.Outline()
				}
				if components.Hand(timeBtn).Clicked() {
					if timeOpen {
						m.CloseTimeEntry(tab.Issue.ID)
					} else {
						// 在编辑界面点击登记工时：保留编辑草稿并立即切出工时面板
						m.HideIssueEdit(tab.Issue.ID)
						m.OpenTimeEntry(tab.Issue)
					}
				}
				if components.Hand(components.LabelButton("写评论", "写评论").Outline()).Clicked() {
					// 在编辑界面点击写评论：保留编辑草稿并立即切到评论页签
					m.HideIssueEdit(tab.Issue.ID)
					m.CloseTimeEntry(tab.Issue.ID)
					state.tab = "评论"
				}
				if components.Hand(components.LabelButton("建子任务", "建子任务").Outline()).Clicked() {
					m.HideIssueEdit(tab.Issue.ID)
					m.OpenNewIssue(&tab.Issue)
				}
			}
			v.Checkbox(&state.raw, "原文")
		})
		if m.Message != "" {
			components.Row(func() {
				v.Wrap(m.Message).Grow(1).Color(theme.Accent)
				if components.Hand(v.Button("×").Ghost()).Clicked() {
					m.Message = ""
				}
			})
		}
		if tab.Loading {
			components.Small("正在读取详情…")
			return
		}
		if tab.Err != "" {
			v.Wrap(tab.Err).FillWidth().Color(theme.Warn)
			if components.Secondary("重新加载") {
				m.ReloadTab(tab.Key)
			}
			return
		}
		x := &tab.Issue
		if x.ID == 0 && tab.Wiki.Title == "" {
			components.Small("未能载入详情")
			return
		}
		rctx := m.richContextFor(tab)
		if w := tab.Wiki; w.Title != "" {
			v.TextSelectionArea(&state.headerSelection).FillWidth().Gap(6).Children(func() {
				v.Wrap(w.Title).FontSize(23).Bold().FillWidth()
				components.Small(fmt.Sprintf("版本 %d    ·    %s    ·    %s", w.Version, w.Author.Name, date(w.Updated)))
			})
			v.Divider()
			v.Key(tab.Key)
			scroll := v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12)
			m.bindTabScroll(scroll, state, "Wiki", !tab.Loading)
			scroll.Children(func() {
				v.TextSelectionArea(&state.selection).FillWidth().Children(func() {
					m.rich(state, "Wiki", w.Text, rctx, w.Attachments)
					for _, a := range w.Attachments {
						body(a.Filename)
						m.media(state, a)
					}
				})
			})
			return
		}
		if m.EditDraft(x.ID).Open {
			m.issueEditPanel(x)
			return
		}
		v.TextSelectionArea(&state.headerSelection).FillWidth().PadRight(12).Gap(6).Children(func() {
			if x.Parent.ID > 0 {
				parentText := fmt.Sprintf("父任务 #%d", x.Parent.ID)
				if strings.TrimSpace(x.Parent.Subject) != "" {
					parentText += "：" + x.Parent.Subject
				}
				if components.Hand(components.LabelButton(parentText, fmt.Sprintf("父任务 #%d", x.Parent.ID)).Ghost()).Clicked() {
					m.navigateToRow(r.Row{ID: x.Parent.ID, Title: x.Parent.Subject}, true)
				}
			}
			v.Paragraph(x.Subject, 3).FontSize(22).Bold().FillWidth()
			components.Small(fmt.Sprintf("由 %s 创建于 %s    ·    更新于 %s", x.Author.Name, date(x.Created), date(x.Updated)))
		})

		if m.TimeDraft(x.ID).Open {
			m.timeEntryPanel(x)
		}

		commentCount := 0
		for _, j := range x.Journals {
			if strings.TrimSpace(j.Notes) != "" {
				commentCount++
			}
		}
		activityCount := commentCount
		if state.showActivity {
			activityCount = len(x.Journals)
		}
		if state.tab != "评论" {
			state.tab = "详情"
		}
		tabs := []string{"详情", "评论"}
		counts := map[string]int{"评论": activityCount}
		old := state.tab
		v.Tabs(&state.tab, tabs, func(t string) string {
			if n := counts[t]; n > 0 {
				return fmt.Sprintf("%s  %d", t, n)
			}
			return t
		}).FillWidth()
		if old != state.tab {
			state.selection = v.TextSelectionState{}
		}
		if state.tab == "评论" {
			components.Row(func() {
				v.TextField(&state.notes, "查找评论", "在评论、作者或动态中查找").Grow(1)
				v.Checkbox(&state.showActivity, fmt.Sprintf("展开动态 (%d)", len(x.Journals)))
			})
		}
		v.Key(tab.Key + "/" + state.tab)
		scroll := v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12)
		m.bindTabScroll(scroll, state, state.tab, !tab.Loading)
		scroll.Children(func() {
			v.TextSelectionArea(&state.selection).FillWidth().Gap(12).Children(func() {
				if state.tab == "评论" {
					m.history(state, x, rctx)
					return
				}

				// 1. 统一属性卡片：默认展示关键字段（含分支名称及有值的指派给多人），其余收纳至「详细属性」
				type attrItem struct {
					k string
					v any
				}
				var branchField *r.Ref
				var multiField *r.Ref
				var detailFields []r.Ref
				for i := range x.Fields {
					f := x.Fields[i]
					switch {
					case branchField == nil && isBranchFieldName(f.Name):
						cp := f
						branchField = &cp
					case multiField == nil && isMultiAssigneeFieldName(f.Name):
						cp := f
						multiField = &cp
					default:
						detailFields = append(detailFields, f)
					}
				}
				var primaryExtra []attrItem
				if branchField != nil {
					primaryExtra = append(primaryExtra, attrItem{branchField.Name, branchField.Value})
				}
				if multiField != nil {
					if mv := m.formatMultiAssigneeValue(x, multiField.Value); mv != "" {
						primaryExtra = append(primaryExtra, attrItem{multiField.Name, mv})
					} else {
						detailFields = append(detailFields, *multiField)
					}
				}

				var extraAttrs []attrItem
				extraAttrs = append(extraAttrs, attrItem{"开始日期", x.Start})
				if x.Category.Name != "" {
					extraAttrs = append(extraAttrs, attrItem{"类别", x.Category.Name})
				}
				if x.Closed != "" {
					extraAttrs = append(extraAttrs, attrItem{"关闭于", date(x.Closed)})
				}
				extraAttrs = append(extraAttrs,
					attrItem{"项目", x.Project.Name},
					attrItem{"跟踪", x.Tracker.Name},
					attrItem{"作者", x.Author.Name},
					attrItem{"创建于", date(x.Created)},
					attrItem{"更新于", date(x.Updated)},
				)
				if len(x.Watchers) > 0 {
					extraAttrs = append(extraAttrs, attrItem{"关注者", names(x.Watchers)})
				}
				extraCount := len(extraAttrs) + len(detailFields)

				v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(14).Gap(9).Children(func() {
					pair("状态", x.Status.Name, "优先级", x.Priority.Name)
					pair("指派给", x.Assignee.Name, "目标版本", x.Version.Name)
					pair("% 完成", fmt.Sprintf("%d%%", x.Progress), "计划完成日期", x.Due)
					pair("耗时", formatSpentText(x.Spent, x.TotalSpent), "预期时间", hours(x.Estimate))
					for i := 0; i < len(primaryExtra); i += 2 {
						if i+1 < len(primaryExtra) {
							pair(primaryExtra[i].k, primaryExtra[i].v, primaryExtra[i+1].k, primaryExtra[i+1].v)
						} else {
							attr(primaryExtra[i].k, primaryExtra[i].v)
						}
					}

					if extraCount > 0 {
						components.Row(func() {
							toggleText := fmt.Sprintf("▸ 详细属性 (%d)", extraCount)
							toggleLabel := "展开详细属性"
							if state.showDetailAttrs {
								toggleText = "▾ 详细属性"
								toggleLabel = "收起详细属性"
							}
							if components.Hand(components.LabelButton(toggleText, toggleLabel).Ghost().Height(26).PadX(6)).Clicked() {
								state.showDetailAttrs = !state.showDetailAttrs
							}
						})
					}

					if state.showDetailAttrs {
						v.Divider()
						for i := 0; i < len(extraAttrs); i += 2 {
							if i+1 < len(extraAttrs) {
								pair(extraAttrs[i].k, extraAttrs[i].v, extraAttrs[i+1].k, extraAttrs[i+1].v)
							} else {
								attr(extraAttrs[i].k, extraAttrs[i].v)
							}
						}
						if len(detailFields) > 0 {
							v.Divider()
							for i := 0; i < len(detailFields); i += 2 {
								if i+1 < len(detailFields) {
									pair(detailFields[i].Name, detailFields[i].Value, detailFields[i+1].Name, detailFields[i+1].Value)
								} else {
									attr(detailFields[i].Name, detailFields[i].Value)
								}
							}
						}
					}
				})

				// 2. 描述区（含引用按钮）
				v.Divider()
				components.Row(func() {
					components.Title("描述")
					v.Spacer()
					if strings.TrimSpace(x.Description) != "" {
						if components.Hand(components.LabelButton("引用", "引用描述").Ghost()).Clicked() {
							m.QuoteJournal(x.ID, x.Author.Name, x.Description)
							state.tab = "评论"
						}
					}
				})
				m.rich(state, "描述", x.Description, rctx, x.Attachments)

				// 3. 附件区（单行紧凑条目列举，按需展开媒体预览）
				if len(x.Attachments) > 0 {
					v.Divider()
					components.Title(fmt.Sprintf("附件 (%d)", len(x.Attachments)))
					v.Column().FillWidth().Gap(6).Children(func() {
						for idx, a := range x.Attachments {
							v.Key(fmt.Sprintf("att-row-%d-%d", a.ID, idx))
							m.attachmentRow(state, a)
						}
					})
				}

				// 4. 子任务与相关的问题（对照图 4 放在详情页下方）
				v.Divider()
				m.relationsSection(x)
			})
		})
	})
}

func (m *model) attachmentRow(state *tabViewState, a r.Attachment) {
	if state.openAttachments == nil {
		state.openAttachments = make(map[int]bool)
	}
	v.Column().FillWidth().Background(theme.Faint).Radius(7).PadX(10).PadY(7).Gap(6).Children(func() {
		v.Row().FillWidth().Items(v.Center).Gap(10).Children(func() {
			v.Text(a.Filename).Bold().Ellipsis().Basis(0).Grow(1)
			meta := strings.Join(nonempty(
				formatDraftBytes(int64(a.Filesize)),
				a.Author.Name,
				date(a.Created),
			), " · ")
			if meta != "" {
				components.Small(meta)
			}
			if a.ID > 0 && (a.Kind() == "image" || a.Kind() == "video") {
				expanded := state.openAttachments[a.ID]
				btnTxt := "预览"
				if expanded {
					btnTxt = "收起"
				}
				if components.Hand(components.LabelButton(btnTxt, btnTxt+" "+a.Filename).Outline()).Clicked() {
					state.openAttachments[a.ID] = !expanded
				}
			}
		})
		if a.Description != "" {
			components.Small(a.Description)
		}
		if a.ID > 0 && state.openAttachments[a.ID] {
			m.media(state, a)
		}
	})
}

func (m *model) relationsSection(x *r.Issue) {
	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(8).Children(func() {
		components.Row(func() {
			components.Title(fmt.Sprintf("子任务 (%d)", len(x.Children)))
			v.Spacer()
			if components.Hand(components.LabelButton("+ 新增", "添加子任务").Outline()).Clicked() {
				m.OpenNewIssue(x)
			}
		})
		if len(x.Children) == 0 {
			components.Small("无子任务")
		} else {
			for _, child := range x.Children {
				m.relatedRow("子任务", child.ID, child.Subject, "")
			}
		}
	})

	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(8).Children(func() {
		components.Title(fmt.Sprintf("相关的问题 (%d)", len(x.Relations)))
		if len(x.Relations) == 0 {
			components.Small("无相关任务")
		} else {
			for _, rel := range x.Relations {
				other := rel.To
				if other == x.ID {
					other = rel.From
				}
				m.relatedRow(relationLabel(rel.Kind), other, rel.Subject, rel.Status)
			}
		}
	})

	if len(x.Changesets) > 0 {
		v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(8).Children(func() {
			components.Title(fmt.Sprintf("关联提交 (%d)", len(x.Changesets)))
			for _, change := range x.Changesets {
				body(change.Revision + "   " + change.Comments)
			}
		})
	}
}

func (m *model) relatedRow(label string, id int, subject, status string) {
	title := strings.TrimSpace(subject)
	if title == "" {
		title = fmt.Sprintf("工单 #%d", id)
	}
	v.Row().FillWidth().Items(v.Center).Gap(10).Children(func() {
		if components.Secondary(fmt.Sprintf("%s  #%d", label, id)) {
			m.navigateToRow(r.Row{ID: id, Title: subject}, true)
		}
		v.Wrap(title).Basis(0).Grow(1).Bold()
		if status != "" {
			components.Small(status)
		}
	})
}

func (m *model) history(state *tabViewState, x *r.Issue, rctx richContext) {
	m.commentComposer(state, x, rctx)
	shown := 0
	for i := len(x.Journals) - 1; i >= 0; i-- {
		j := x.Journals[i]
		hasNote := strings.TrimSpace(j.Notes) != ""
		if !state.showActivity && !hasNote {
			continue
		}
		var changes []string
		for _, d := range j.Details {
			label := d.Name
			if d.Property == "cf" {
				for _, field := range x.Fields {
					if fmt.Sprint(field.ID) == label {
						label = field.Name
						break
					}
				}
			}
			changes = append(changes, label+"   "+value(d.Old)+" → "+value(d.New))
		}
		text := strings.Join(changes, "\n")
		haystack := j.User.Name + " " + j.Notes
		if state.showActivity {
			haystack += " " + text
		}
		if !strings.Contains(strings.ToLower(haystack), strings.ToLower(state.notes)) {
			continue
		}
		shown++
		label := j.User.Name + "   ·   " + date(j.Created)
		if j.Private {
			label += "   ·   私有备注"
		}
		components.Row(func() {
			v.Wrap(label).Bold().Color(theme.Accent).Basis(0).Grow(1)
			if hasNote {
				if components.Hand(components.LabelButton("引用", fmt.Sprintf("引用评论 %d", j.ID)).Ghost()).Clicked() {
					m.QuoteJournal(x.ID, j.User.Name, j.Notes)
				}
			}
		})
		if state.showActivity && text != "" {
			v.Wrap(text).Muted().FillWidth()
		}
		if j.Notes != "" {
			m.rich(state, fmt.Sprintf("评论 %d", i), j.Notes, rctx, x.Attachments)
		}
		v.Divider()
	}
	if shown == 0 {
		if state.showActivity {
			components.Small("没有匹配的动态记录")
		} else {
			components.Small("暂无评论（可勾选“展开动态”查看变更记录）")
		}
	}
}
