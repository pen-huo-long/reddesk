package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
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

func attrRow(k string, render func()) {
	v.Row().FillWidth().Items(v.Center).Gap(10).Children(func() {
		v.Wrap(k).Width(118).Shrink(0).FontSize(13).Muted()
		v.Row().Basis(0).Grow(1).Items(v.Center).Children(render)
	})
}

func pairRow(k string, left func(), l string, right func()) {
	v.Row().FillWidth().Items(v.Center).Gap(12).Children(func() {
		v.Column().Basis(0).Grow(1).Children(func() { attrRow(k, left) })
		v.Column().Basis(0).Grow(1).Children(func() { attrRow(l, right) })
	})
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
		userLogins:    m.UserLogins,
		userVer:       m.UserVer,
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
					// 在编辑界面点击写评论：保留编辑草稿并跳到页面底部展开评论输入区
					m.HideIssueEdit(tab.Issue.ID)
					m.CloseTimeEntry(tab.Issue.ID)
					state.commentComposerOpen = true
					state.scrollToBottom = 3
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
		if tab.PendingNote > 0 {
			state.targetNote = tab.PendingNote
			state.highlightNote = tab.PendingNote
			state.jumpToNote = 4
			state.jumpToComments = 0
			state.scrollToBottom = 0
			state.noteTopY = 0
			state.noteOffset = 0
			// 若目标 note 为纯字段变更动态，自动展开动态确保可定位到
			if tab.PendingNote >= 1 && tab.PendingNote <= len(x.Journals) {
				if strings.TrimSpace(x.Journals[tab.PendingNote-1].Notes) == "" {
					state.showActivity = true
				}
			}
			tab.PendingNote = 0
		}
		// 统一单页布局：顶部提供「详情」「评论」快捷跳转按钮
		components.Row(func() {
			detailBtn := components.LabelButton("详情", "跳转详情").Ghost().Height(28).PadX(10)
			if components.Hand(detailBtn).Clicked() {
				state.jumpToComments = 0
				state.jumpToNote = 0
				state.scrollToBottom = 0
				state.hasPending = true
				state.pendingSubTab = "统一"
				state.pendingScroll = 0
			}
			cLabel := "评论"
			if activityCount > 0 {
				cLabel = fmt.Sprintf("评论  %d", activityCount)
			}
			if components.Hand(components.LabelButton(cLabel, "跳转评论").Ghost().Height(28).PadX(10)).Clicked() {
				state.jumpToNote = 0
				state.jumpToComments = 3
			}
			v.Spacer()
		})
		v.Divider()
		v.Key(tab.Key + "/unified")
		scroll := v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12)
		m.bindTabScroll(scroll, state, "统一", !tab.Loading)
		if pst := scroll.ScrollState(); pst != nil {
			if pst.Offset != state.lastUnifiedScroll {
				diff := pst.Offset - state.lastUnifiedScroll
				if diff < 0 {
					diff = -diff
				}
				if diff > 0.5 {
					for _, doc := range state.read.docs {
						doc.hoveringLink = false
						doc.hoverLinkID = 0
						doc.hoverTarget = gfx.ID{}
					}
				}
				state.lastUnifiedScroll = pst.Offset
			}
			if state.scrollToBottom > 0 {
				if pst.Max() > 0 {
					target := pst.Max()
					pst.ScrollTo(target)
					state.scrollOffset["统一"] = target
				}
				state.scrollToBottom--
			} else if state.jumpToNote > 0 {
				if state.noteOffset >= 0 && state.noteTopY > 0 {
					target := min(max(state.noteOffset-12, 0), pst.Max())
					pst.ScrollTo(target)
					state.scrollOffset["统一"] = target
				}
				state.jumpToNote--
			} else if state.jumpToComments > 0 {
				if state.commentsOffset >= 0 && state.commentsTopY > 0 {
					target := min(max(state.commentsOffset-8, 0), pst.Max())
					pst.ScrollTo(target)
					state.scrollOffset["统一"] = target
				}
				state.jumpToComments--
			}
		}
		scroll.Draw(func(d *v.DrawContext) {
			state.scrollTopY = d.Rect.Y
			if state.scrollToBottom > 0 || state.jumpToComments > 0 || state.jumpToNote > 0 {
				d.Frame.RequestRelayout()
			}
		})
		scroll.Children(func() {
			v.TextSelectionArea(&state.selection).FillWidth().Gap(12).Children(func() {
				// 1. 统一属性卡片：默认展示关键字段（复用工作台状态/优先级/完成度视觉），其余收纳至「详细属性」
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
					pairRow("状态", func() {
						if strings.TrimSpace(x.Status.Name) != "" {
							renderStatusBadge(x.Status.Name, false)
						} else {
							v.Text("—")
						}
					}, "优先级", func() {
						if strings.TrimSpace(x.Priority.Name) != "" {
							renderPriorityText(x.Priority.Name)
						} else {
							v.Text("—")
						}
					})
					pair("指派给", x.Assignee.Name, "目标版本", x.Version.Name)
					pairRow("% 完成", func() {
						renderProgressBar(x.Progress)
					}, "计划完成日期", func() {
						v.Wrap(value(x.Due))
					})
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
							state.commentComposerOpen = true
							state.scrollToBottom = 3
						}
					}
				})
				m.rich(state, "描述", x.Description, rctx, x.Attachments)

				// 2.5 检查列表（Redmine Checklists 插件数据）
				if len(x.Checklists) > 0 {
					v.Divider()
					m.checklistsSection(x)
				}

				// 3. 附件区（默认收起，点击展开/收起单行条目列表）
				if len(x.Attachments) > 0 {
					v.Divider()
					components.Row(func() {
						toggleText := fmt.Sprintf("▸ 附件 (%d)", len(x.Attachments))
						toggleLabel := "展开附件"
						if state.showAttachments {
							toggleText = fmt.Sprintf("▾ 附件 (%d)", len(x.Attachments))
							toggleLabel = "收起附件"
						}
						if components.Hand(components.LabelButton(toggleText, toggleLabel).Ghost().Height(28).PadX(6)).Clicked() {
							state.showAttachments = !state.showAttachments
						}
					})
					if state.showAttachments {
						v.Column().FillWidth().Gap(6).Children(func() {
							for idx, a := range x.Attachments {
								v.Key(fmt.Sprintf("att-row-%d-%d", a.ID, idx))
								m.attachmentRow(state, a)
							}
						})
					}
				}

				// 4. 子任务与相关的问题（单行紧凑 6 列可选中列表，支持折叠且 >15 默认收起）
				v.Divider()
				m.relationsSection(state, x)

				// 5. 评论与动态区（直接接在详情下方）
				v.Divider()
				v.Row().FillWidth().Items(v.Center).Gap(10).Draw(func(d *v.DrawContext) {
					state.commentsTopY = d.Rect.Y
					if cur := scroll.ScrollState(); cur != nil && state.scrollTopY > 0 {
						state.commentsOffset = cur.Offset + (d.Rect.Y - state.scrollTopY)
					}
				}).Children(func() {
					titleText := "评论"
					if activityCount > 0 {
						titleText = fmt.Sprintf("评论 (%d)", activityCount)
					}
					components.Title(titleText)
					v.Spacer()
					v.TextField(&state.notes, "查找评论", "查找评论/作者/动态").Width(220)
					v.Checkbox(&state.showActivity, fmt.Sprintf("展开动态 (%d)", len(x.Journals)))
				})
				m.historyList(scroll, state, x, rctx)

				// 6. 页面最底部评论输入区（默认折叠为入口条，点击展开编辑框）
				draft := m.CommentDraft(x.ID)
				hasDraft := strings.TrimSpace(draft.Notes) != "" || len(draft.Attachments) > 0 || draft.Err != "" || draft.Submitting
				if state.commentComposerOpen || hasDraft {
					m.commentComposer(state, x, rctx)
				} else {
					v.Row().FillWidth().Background(theme.Faint).Radius(8).PadX(12).PadY(10).Items(v.Center).Gap(10).Children(func() {
						components.Small("按 Ctrl/Shift 或点击右侧按钮即可回复评论")
						v.Spacer()
						if components.Hand(components.LabelButton("+ 写评论", "展开写评论").Outline().Height(28).PadX(12)).Clicked() {
							state.commentComposerOpen = true
							state.scrollToBottom = 3
						}
					})
				}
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

type compactRelItem struct {
	relKind  string
	tracker  string
	id       int
	subject  string
	status   string
	assignee string
	progress int
}

func (m *model) buildCompactRelItem(relKind, tracker string, id int, subject, status, assignee string, progress int) compactRelItem {
	item := compactRelItem{
		relKind:  relKind,
		tracker:  strings.TrimSpace(tracker),
		id:       id,
		subject:  strings.TrimSpace(subject),
		status:   strings.TrimSpace(status),
		assignee: strings.TrimSpace(assignee),
		progress: progress,
	}
	if b, ok := m.IssueRefs[id]; ok {
		if item.tracker == "" {
			item.tracker = b.Tracker
		}
		if item.subject == "" {
			item.subject = b.Subject
		}
		if item.status == "" {
			item.status = b.Status
		}
		if item.assignee == "" {
			item.assignee = b.Assignee
		}
		if item.progress == 0 && b.Progress != 0 {
			item.progress = b.Progress
		}
	}
	if item.subject == "" {
		item.subject = fmt.Sprintf("工单 #%d", id)
	}
	return item
}

type compactRelLayout struct {
	kindW, idW, stateW, ownerW float32
}

func measureCompactRelLayout(items []compactRelItem) compactRelLayout {
	return measureCompactRelLayoutWithCanvas(items, v.Canvas())
}

func measureCompactRelLayoutWithCanvas(items []compactRelItem, canvas *gfx.Canvas) compactRelLayout {
	var maxKind, maxID, maxState, maxOwner float32
	for _, it := range items {
		if it.tracker != "" {
			if w := measureStyledWidth(canvas, it.tracker, 12, true); w > maxKind {
				maxKind = w
			}
		}
		if it.id > 0 {
			if w := measureStyledWidth(canvas, fmt.Sprintf("#%d", it.id), 13, true); w > maxID {
				maxID = w
			}
		}
		if it.status != "" {
			if w := measureStyledWidth(canvas, it.status, 11, true); w > maxState {
				maxState = w
			}
		}
		if it.assignee != "" {
			if w := measureStyledWidth(canvas, it.assignee, 12, false); w > maxOwner {
				maxOwner = w
			}
		}
	}
	var l compactRelLayout
	if maxKind > 0 {
		l.kindW = min(max(maxKind+6, 28), 84)
	}
	if maxID > 0 {
		l.idW = min(max(maxID+6, 40), 76)
	}
	if maxState > 0 {
		l.stateW = min(max(maxState+14, 48), 92)
	}
	if maxOwner > 0 {
		l.ownerW = min(max(maxOwner+10, 44), 220)
	}
	return l
}

func (m *model) checklistsSection(x *r.Issue) {
	total, done := 0, 0
	for _, it := range x.Checklists {
		if it.Section {
			continue
		}
		total++
		if it.Done {
			done++
		}
	}
	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(6).Children(func() {
		components.Row(func() {
			title := "检查列表"
			if total > 0 {
				title = fmt.Sprintf("检查列表 (%d/%d)", done, total)
			}
			components.Title(title)
		})
		for _, it := range x.Checklists {
			if it.Section {
				v.Text(it.Subject).FontSize(12).Bold().Color(theme.InkMuted).PadTop(4)
				continue
			}
			v.Row().FillWidth().Items(v.Center).Gap(8).PadX(6).PadY(3).Children(func() {
				if it.Done {
					v.Text("☑").FontSize(14).Color(theme.Success).Shrink(0)
					v.Wrap(it.Subject).Basis(0).Grow(1).Muted()
				} else {
					v.Text("☐").FontSize(14).Color(theme.InkMuted).Shrink(0)
					v.Wrap(it.Subject).Basis(0).Grow(1)
				}
			})
		}
	})
}

func defaultSectionOpen(count int) bool {
	return count <= 15
}

func (m *model) relationsSection(state *tabViewState, x *r.Issue) {
	if state.relInitIssueID != x.ID {
		state.relInitIssueID = x.ID
		state.childrenOpen = defaultSectionOpen(len(x.Children))
		state.relationsOpen = defaultSectionOpen(len(x.Relations))
	}
	children := make([]compactRelItem, 0, len(x.Children))
	for _, ch := range x.Children {
		children = append(children, m.buildCompactRelItem("子任务", ch.Tracker.Name, ch.ID, ch.Subject, ch.Status, ch.Assignee, ch.Progress))
	}
	rels := make([]compactRelItem, 0, len(x.Relations))
	for _, rel := range x.Relations {
		other := rel.To
		if other == x.ID {
			other = rel.From
		}
		rels = append(rels, m.buildCompactRelItem(rel.Kind, rel.Tracker, other, rel.Subject, rel.Status, rel.Assignee, rel.Progress))
	}
	all := make([]compactRelItem, 0, len(children)+len(rels))
	all = append(all, children...)
	all = append(all, rels...)
	layout := measureCompactRelLayout(all)

	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(6).Children(func() {
		components.Row(func() {
			arrow := "▸"
			if state.childrenOpen {
				arrow = "▾"
			}
			if components.Hand(components.LabelButton(fmt.Sprintf("%s 子任务 (%d)", arrow, len(children)), "切换子任务").Ghost().Height(28).PadX(4)).Clicked() {
				state.childrenOpen = !state.childrenOpen
			}
			v.Spacer()
			if components.Hand(components.LabelButton("+ 新增", "添加子任务").Outline()).Clicked() {
				m.OpenNewIssue(x)
			}
		})
		if state.childrenOpen {
			if len(children) == 0 {
				components.Small("无子任务")
			} else {
				for _, it := range children {
					m.compactRelatedRow(it, layout, fmt.Sprintf("子任务 #%d", it.id))
				}
			}
		}
	})

	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(6).Children(func() {
		components.Row(func() {
			arrow := "▸"
			if state.relationsOpen {
				arrow = "▾"
			}
			if components.Hand(components.LabelButton(fmt.Sprintf("%s 相关的问题 (%d)", arrow, len(rels)), "切换相关的问题").Ghost().Height(28).PadX(4)).Clicked() {
				state.relationsOpen = !state.relationsOpen
			}
			v.Spacer()
		})
		if state.relationsOpen {
			if len(rels) == 0 {
				components.Small("无相关任务")
			} else {
				for _, it := range rels {
					m.compactRelatedRow(it, layout, fmt.Sprintf("%s #%d", relationLabel(it.relKind), it.id))
				}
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

func (m *model) compactRelatedRow(it compactRelItem, layout compactRelLayout, hitLabel string) {
	tip := ""
	if it.relKind != "" && it.relKind != "relates" && it.relKind != "子任务" {
		tip = relationLabel(it.relKind)
	}
	base := v.ButtonBase(hitLabel).FillWidth().Background(theme.White).Radius(6).PadX(10).PadY(6)
	if tip != "" {
		base = base.Tooltip(tip)
	}
	btn := components.HoverCard(base).Children(func() {
		v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
			if layout.kindW > 0 {
				v.Row().Width(layout.kindW).Shrink(0).Items(v.Center).Children(func() {
					if it.tracker != "" {
						_, kfg := trackerBadgeStyle(it.tracker)
						v.Text(it.tracker).FontSize(12).Bold().Color(kfg).Ellipsis()
					}
				})
			}
			if layout.idW > 0 {
				v.Row().Width(layout.idW).Shrink(0).Items(v.Center).Children(func() {
					if it.id > 0 {
						v.Text(fmt.Sprintf("#%d", it.id)).FontSize(13).Bold().Color(theme.Accent)
					}
				})
			}
			v.Text(it.subject).FontSize(13).Bold().Ellipsis().Basis(0).Grow(1)
			if layout.stateW > 0 {
				v.Row().Width(layout.stateW).Shrink(0).Items(v.Center).Justify(v.Center).Children(func() {
					renderStatusBadge(it.status, true)
				})
			}
			if layout.ownerW > 0 {
				v.Row().Width(layout.ownerW).Shrink(0).Items(v.Center).Children(func() {
					if it.assignee != "" {
						v.Text(it.assignee).FontSize(12).Muted().Ellipsis()
					}
				})
			}
			renderProgressBar(it.progress)
		})
	})
	if btn.Clicked() {
		m.navigateToRow(r.Row{ID: it.id, Title: it.subject}, true)
	}
}

func (m *model) historyList(scroll v.Box, state *tabViewState, x *r.Issue, rctx richContext) {
	shown := 0
	for i := 0; i < len(x.Journals); i++ {
		noteNum := i + 1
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
		label := fmt.Sprintf("#note-%d  ·  %s   ·   %s", noteNum, j.User.Name, date(j.Created))
		if j.Private {
			label += "   ·   私有备注"
		}
		card := v.Column().FillWidth().Gap(6)
		if state.highlightNote == noteNum {
			card = card.Background(theme.Blue).Border(1, theme.Accent).Radius(7).PadX(10).PadY(8)
		} else {
			card = card.PadY(2)
		}
		if state.targetNote == noteNum {
			card.Draw(func(d *v.DrawContext) {
				state.noteTopY = d.Rect.Y
				if cur := scroll.ScrollState(); cur != nil && state.scrollTopY > 0 {
					state.noteOffset = cur.Offset + (d.Rect.Y - state.scrollTopY)
				}
			})
		}
		card.Children(func() {
			components.Row(func() {
				v.Wrap(label).Bold().Color(theme.Accent).Basis(0).Grow(1)
				if hasNote {
					if components.Hand(components.LabelButton("引用", fmt.Sprintf("引用评论 %d", j.ID)).Ghost()).Clicked() {
						m.QuoteJournal(x.ID, j.User.Name, j.Notes)
						state.commentComposerOpen = true
						state.scrollToBottom = 3
					}
				}
			})
			if state.showActivity && text != "" {
				v.Wrap(text).Muted().FillWidth()
			}
			if j.Notes != "" {
				m.rich(state, fmt.Sprintf("评论 %d", i), j.Notes, rctx, x.Attachments)
			}
		})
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
