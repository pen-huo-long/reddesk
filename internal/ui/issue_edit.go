package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/vivaui/viva/app"
	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

func selectRef(label string, val *int, refs []r.Ref, allowEmpty bool, emptyLabel string, disabled bool) {
	selectRefWithFallback(label, val, refs, allowEmpty, emptyLabel, "", disabled)
}

func selectRefWithFallback(label string, val *int, refs []r.Ref, allowEmpty bool, emptyLabel, fallbackName string, disabled bool) {
	var ids []int
	names := make(map[int]string, len(refs)+2)
	if allowEmpty {
		ids = append(ids, 0)
		names[0] = emptyLabel
	}
	for _, item := range refs {
		if item.ID <= 0 || slices.Contains(ids, item.ID) {
			continue
		}
		ids = append(ids, item.ID)
		names[item.ID] = item.Name
	}
	if *val > 0 && !slices.Contains(ids, *val) {
		ids = append(ids, *val)
		if strings.TrimSpace(fallbackName) != "" {
			names[*val] = fallbackName
		} else {
			names[*val] = fmt.Sprintf("#%d", *val)
		}
	}
	if len(ids) == 0 {
		ids = []int{0}
		names[0] = emptyLabel
	}
	v.Select(val, ids, func(id int) string {
		if n, ok := names[id]; ok && n != "" {
			return n
		}
		return emptyLabel
	}).Label(label).Disabled(disabled).FillWidth()
}

func formGridCols(viewportW float32) int {
	switch {
	case viewportW >= 1420:
		return 4
	case viewportW >= 1080:
		return 3
	default:
		return 2
	}
}

type formGridCell struct {
	span   int
	render func()
}

func renderFormGrid(cols int, cells []formGridCell) {
	if cols < 1 {
		cols = 2
	}
	row := make([]formGridCell, 0, cols)
	used := 0
	flush := func() {
		if len(row) == 0 {
			return
		}
		v.Row().FillWidth().Gap(12).Items(v.End).Children(func() {
			for _, c := range row {
				v.Column().Basis(0).Grow(float32(c.span)).Gap(4).Children(c.render)
			}
			for used < cols {
				v.Column().Basis(0).Grow(1)
				used++
			}
		})
		row = row[:0]
		used = 0
	}
	for _, c := range cells {
		sp := c.span
		if sp <= 0 {
			sp = 1
		}
		if sp > cols {
			sp = cols
		}
		if used > 0 && used+sp > cols {
			flush()
		}
		row = append(row, formGridCell{span: sp, render: c.render})
		used += sp
		if used >= cols {
			flush()
		}
	}
	flush()
}

func isWideCustomFieldName(name string) bool {
	s := strings.TrimSpace(name)
	return strings.Contains(s, "分支") || strings.Contains(s, "说明") || strings.Contains(s, "备注") || strings.Contains(s, "描述")
}

func (m *model) formatMultiAssigneePreview(raw string) string {
	sel := parseSelectedUserIDs(raw)
	if len(sel) == 0 {
		return "未选择"
	}
	var ids []int
	for id := range sel {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, m.resolveAssigneeName(id, ""))
	}
	if len(names) > 6 {
		return fmt.Sprintf("%s 等 %d 人", strings.Join(names[:6], "、"), len(names))
	}
	return strings.Join(names, "、")
}

func (m *model) renderCustomFieldInputs(prefix string, fields []workbench.CustomFieldInput, cols int) {
	cells := make([]formGridCell, 0, len(fields))
	for i := range fields {
		f := &fields[i]
		label := f.Name
		if f.Required {
			label += " *"
		}
		controlLabel := prefix + f.Name
		isMultiUser := isMultiAssigneeFieldName(f.Name) || (f.Format == "user" && f.Multiple)
		span := 1
		switch {
		case isMultiUser:
			span = cols
		case isWideCustomFieldName(f.Name):
			span = min(2, cols)
		}
		cells = append(cells, formGridCell{
			span: span,
			render: func() {
				components.Small(label)
				if isMultiUser {
					preview := m.formatMultiAssigneePreview(f.Value)
					v.Row().FillWidth().Items(v.Center).Gap(8).Background(theme.White).Border(1, theme.Border).Radius(6).PadX(10).PadY(5).Children(func() {
						v.Text(preview).FontSize(13).Ellipsis().Basis(0).Grow(1)
						if components.Hand(components.LabelButton("选择成员", "选择 "+controlLabel).Outline().Height(26).PadX(10)).Clicked() {
							m.openMultiAssigneeModal(f.Name, &f.Value)
						}
						if strings.TrimSpace(f.Value) != "" {
							if components.Hand(components.LabelButton("清空", "清空 "+controlLabel).Ghost().Height(26).PadX(8)).Clicked() {
								f.Value = ""
							}
						}
					})
					return
				}
				if len(f.Options) > 0 && !f.Multiple {
					vals := make([]string, 0, len(f.Options)+2)
					labels := make(map[string]string, len(f.Options)+2)
					hasEmpty := false
					for _, opt := range f.Options {
						if slices.Contains(vals, opt.Value) {
							continue
						}
						vals = append(vals, opt.Value)
						if opt.Value == "" {
							hasEmpty = true
							if strings.TrimSpace(opt.Label) == "" {
								labels[opt.Value] = "--- 请选择 ---"
							} else {
								labels[opt.Value] = opt.Label
							}
						} else if strings.TrimSpace(opt.Label) != "" {
							labels[opt.Value] = opt.Label
						} else {
							labels[opt.Value] = opt.Value
						}
					}
					if !hasEmpty {
						vals = append([]string{""}, vals...)
						labels[""] = "--- 请选择 ---"
					}
					if f.Value != "" && !slices.Contains(vals, f.Value) {
						vals = append(vals, f.Value)
						labels[f.Value] = f.Value
					}
					v.Select(&f.Value, vals, func(val string) string {
						if lbl, ok := labels[val]; ok {
							return lbl
						}
						return val
					}).Label(controlLabel).FillWidth()
					return
				}
				if len(f.PossibleValues) > 0 && !f.Multiple {
					opts := make([]string, 0, len(f.PossibleValues)+2)
					opts = append(opts, "")
					opts = append(opts, f.PossibleValues...)
					if f.Value != "" && !slices.Contains(opts, f.Value) {
						opts = append(opts, f.Value)
					}
					v.Select(&f.Value, opts, func(val string) string {
						if val == "" {
							return "--- 请选择 ---"
						}
						return val
					}).Label(controlLabel).FillWidth()
					return
				}
				if f.Format == "bool" {
					opts := []string{"", "1", "0"}
					if f.Value != "" && !slices.Contains(opts, f.Value) {
						opts = append(opts, f.Value)
					}
					v.Select(&f.Value, opts, func(val string) string {
						switch val {
						case "":
							return "（空）"
						case "1":
							return "是"
						case "0":
							return "否"
						default:
							return val
						}
					}).Label(controlLabel).FillWidth()
					return
				}
				if strings.TrimSpace(f.Name) == "兼容性测试" && !f.Multiple {
					opts := []string{"", "是", "否"}
					if f.Value != "" && !slices.Contains(opts, f.Value) {
						opts = append(opts, f.Value)
					}
					v.Select(&f.Value, opts, func(val string) string {
						if val == "" {
							return "（空）"
						}
						return val
					}).Label(controlLabel).FillWidth()
					return
				}
				if f.Format == "date" || strings.Contains(f.Name, "日期") || strings.Contains(f.Name, "时间") {
					m.datePicker(fmt.Sprintf("%scf:%d", prefix, f.ID), controlLabel, &f.Value, "选择日期", true, false)
					return
				}
				placeholder := f.Name
				if f.Multiple {
					placeholder = "多个值用逗号分隔"
				}
				v.TextField(&f.Value, controlLabel, placeholder).FillWidth()
			},
		})
	}
	renderFormGrid(cols, cells)
}

func (m *model) pickEditFiles(issueID int) {
	post := m.updates.post
	go func() {
		paths, err := app.OpenFiles(app.OpenFileOptions{
			Title:         "选择要上传的附件",
			AllowMultiple: true,
		})
		if err != nil {
			if errors.Is(err, app.ErrCanceled) {
				return
			}
			post(func() {
				if m.Connected() {
					m.EditDraft(issueID).Err = "打开文件选择器失败：" + err.Error()
				}
			})
			return
		}
		if len(paths) == 0 {
			return
		}
		post(func() {
			if m.Connected() {
				m.AddEditFiles(issueID, paths)
			}
		})
	}()
}

func (m *model) issueEditPanel(x *r.Issue) {
	d := m.EditDraft(x.ID)
	tab := m.ActiveTab()
	state := m.viewState(fmt.Sprintf("issue:%d", x.ID))
	rctx := m.richContextFor(tab)
	localImgs, localVer := workbench.LocalImages(d.Attachments)
	editorCtx := rctx
	editorCtx.localImages = localImgs
	editorCtx.localVer = localVer

	trackerRefs := m.ProjectCatalog.Trackers
	if len(trackerRefs) == 0 {
		trackerRefs = m.Catalog.Trackers
	}

	v.Column().Basis(0).Grow(1).FillWidth().Background(theme.Faint).Border(1, theme.Border).Radius(10).Pad(14).Gap(10).Children(func() {
		components.Row(func() {
			components.Title(fmt.Sprintf("编辑工单 · #%d", x.ID))
			v.Spacer()
			if components.Hand(components.LabelButton("收起", "收起编辑").Ghost().Disabled(d.Submitting)).Clicked() {
				m.HideIssueEdit(x.ID)
			}
		})

		if d.Conflict != nil {
			ci := d.Conflict.Issue
			v.Column().FillWidth().Background(theme.WarnPanelBg).Border(1, theme.WarnPanelBorder).Radius(8).Pad(10).Gap(6).Children(func() {
				v.Text("检测到并发修改（服务器已更新于 " + date(d.Conflict.ActualUpdated) + "）").Bold().Color(theme.WarnPanelText)
				components.Small(fmt.Sprintf("最新状态：%s · 指派：%s · 优先级：%s · 完成度：%d%%", ci.Status.Name, ci.Assignee.Name, ci.Priority.Name, ci.Progress))
				components.Small("最新主题：" + ci.Subject)
				components.Row(func() {
					if components.Hand(v.Button("加载最新（放弃修改）").Outline().Disabled(d.Submitting)).Clicked() {
						m.AcceptConflictRefresh(x.ID)
					}
					if components.Hand(v.Button("以我的修改覆盖保存").Primary().Disabled(d.Submitting)).Clicked() {
						m.SubmitIssueEdit(x.ID, true)
					}
				})
			})
		}

		cols := formGridCols(v.PageBounds().Width)
		v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(10).Gap(10).Children(func() {
			v.Column().FillWidth().MaxWidth(1240).Gap(10).Children(func() {
				// 顶部核心属性：项目、跟踪、状态、优先级
				coreCells := []formGridCell{
					{span: 1, render: func() {
						components.Small("项目 *")
						v.Text(x.Project.Name).Bold()
					}},
					{span: 1, render: func() {
						components.Small("跟踪 *")
						selectRefWithFallback("编辑跟踪", &d.TrackerID, trackerRefs, false, x.Tracker.Name, x.Tracker.Name, len(trackerRefs) == 0)
					}},
					{span: 1, render: func() {
						if len(x.Allowed) == 0 {
							components.Small("状态 *（未返回允许状态）")
							selectRefWithFallback("编辑状态", &d.StatusID, []r.Ref{x.Status}, false, x.Status.Name, x.Status.Name, true)
						} else {
							components.Small("状态 *")
							selectRefWithFallback("编辑状态", &d.StatusID, x.Allowed, false, "选择状态", x.Status.Name, false)
						}
					}},
					{span: 1, render: func() {
						components.Small("优先级 *")
						selectRefWithFallback("编辑优先级", &d.PriorityID, m.Catalog.Priorities, false, x.Priority.Name, x.Priority.Name, len(m.Catalog.Priorities) == 0)
					}},
				}
				renderFormGrid(cols, coreCells)

				// 主题
				v.Column().FillWidth().Gap(4).Children(func() {
					components.Small("主题 *")
					v.TextField(&d.Subject, "编辑标题", "输入工单主题").FillWidth()
				})

				// 描述（Textile 工具栏 + 编辑/预览/编辑+预览 + 剪贴板粘贴上传）
				v.Column().FillWidth().Gap(4).Children(func() {
					components.Small("描述")
					m.richEditor(richEditorConfig{
						ID:          "编辑描述",
						FieldLabel:  "编辑描述",
						Placeholder: "工单描述，支持 Textile 语法；可直接粘贴截图或文件上传…",
						Text:        &d.Description,
						Mode:        &d.DescMode,
						Height:      120,
						State:       state,
						Ctx:         editorCtx,
						Attachments: x.Attachments,
						OnPasteFiles: func(paths []string) {
							m.AddEditFiles(x.ID, paths)
						},
						OnPasteImage: func(filename string, data []byte) {
							m.AddEditBytes(x.ID, filename, data)
						},
					})
				})

				// 常规属性自适应多列排布
				propCells := []formGridCell{
					{span: 1, render: func() {
						components.Small("指派给")
						m.assigneePicker("编辑", &m.editAssigneeOpen, &m.editAssigneeSearch, &d.AssignedToID, d.AssigneeName, false)
					}},
					{span: 1, render: func() {
						components.Small("目标版本")
						selectRefWithFallback("编辑目标版本", &d.VersionID, m.ProjectCatalog.Versions, true, "无", x.Version.Name, false)
					}},
					{span: 1, render: func() {
						components.Small("父任务")
						v.TextField(&d.ParentID, "编辑父任务", "父任务编号（可选）").FillWidth()
					}},
					{span: 1, render: func() {
						components.Small("开始日期")
						m.datePicker("edit:start", "编辑开始日期", &d.Start, "选择开始日期", true, false)
					}},
					{span: 1, render: func() {
						components.Small("计划完成日期")
						m.datePicker("edit:due", "编辑计划完成日期", &d.Due, "选择计划完成日期", true, false)
					}},
					{span: 1, render: func() {
						components.Small("预期时间 (h:mm)")
						v.TextField(&d.Estimate, "编辑预期时间", "如 1:30 或 4").FillWidth()
					}},
					{span: 1, render: func() {
						components.Small("% 完成")
						percents := []int{0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
						if !slices.Contains(percents, d.Progress) {
							percents = append(percents, d.Progress)
							slices.Sort(percents)
						}
						v.Select(&d.Progress, percents, func(p int) string {
							return fmt.Sprintf("%d%%", p)
						}).Label("编辑完成度").FillWidth()
					}},
				}
				if len(m.ProjectCatalog.Categories) > 0 || d.CategoryID > 0 {
					propCells = append(propCells, formGridCell{span: 1, render: func() {
						components.Small("类别")
						selectRefWithFallback("编辑类别", &d.CategoryID, m.ProjectCatalog.Categories, true, "无", x.Category.Name, false)
					}})
				}
				renderFormGrid(cols, propCells)

				if len(d.CustomFields) > 0 {
					v.Divider()
					m.renderCustomFieldInputs("编辑字段 ", d.CustomFields, cols)
				}

				v.Divider()
				v.Column().FillWidth().Gap(4).Children(func() {
					components.Small("说明（可选）")
					m.richEditor(richEditorConfig{
						ID:          "变更说明",
						FieldLabel:  "变更说明",
						Placeholder: "可选：附带说明此次变更原因…",
						Text:        &d.Notes,
						Mode:        &d.NotesMode,
						Height:      88,
						State:       state,
						Ctx:         editorCtx,
						Attachments: x.Attachments,
						OnPasteFiles: func(paths []string) {
							m.AddEditFiles(x.ID, paths)
						},
						OnPasteImage: func(filename string, data []byte) {
							m.AddEditBytes(x.ID, filename, data)
						},
					})
				})

				components.Row(func() {
					if components.Hand(components.LabelButton("添加附件", "添加编辑附件").Outline().Disabled(d.Submitting)).Clicked() {
						m.pickEditFiles(x.ID)
					}
				})

				if len(d.Attachments) > 0 {
					v.Column().FillWidth().Gap(6).Children(func() {
						for _, att := range d.Attachments {
							v.Key(fmt.Sprintf("edit-att-%d", att.ID))
							v.Row().FillWidth().Background(theme.White).Radius(6).PadX(10).PadY(6).Items(v.Center).Gap(8).Children(func() {
								v.Text(att.Filename).Bold().Ellipsis().Basis(0).Grow(1)
								if sz := formatDraftBytes(att.Size); sz != "" {
									components.Small(sz)
								}
								switch {
								case att.Uploading:
									components.Small("上传中…")
								case att.Err != "":
									v.Text(att.Err).FontSize(12).Color(theme.Warn)
									if components.Hand(components.LabelButton("重试", "重试编辑附件 "+att.Filename).Outline()).Clicked() {
										m.RetryEditAttachment(x.ID, att.ID)
									}
								default:
									v.Text("已就绪").FontSize(12).Color(theme.Success)
								}
								if components.Hand(components.LabelButton("移除", "移除编辑附件 "+att.Filename).Ghost().Disabled(d.Submitting)).Clicked() {
									m.RemoveEditAttachment(x.ID, att.ID)
								}
							})
						}
					})
				}
			})
		})

		if d.Err != "" {
			v.Wrap(d.Err).FillWidth().Color(theme.Warn)
		}

		components.Row(func() {
			v.Spacer()
			if components.Hand(components.LabelButton("取消", "取消编辑").Outline().Disabled(d.Submitting)).Clicked() {
				m.CloseIssueEdit(x.ID)
			}
			saveLabel := "保存修改"
			if d.Submitting {
				saveLabel = "保存中…"
			} else if d.Uploading() {
				saveLabel = "上传中…"
			}
			if components.Hand(components.LabelButton(saveLabel, "保存修改").Primary().Disabled(d.Submitting || d.Uploading())).Clicked() {
				m.SubmitIssueEdit(x.ID, false)
			}
		})
	})
}

func (m *model) timeEntryPanel(x *r.Issue) {
	d := m.TimeDraft(x.ID)
	if d.ActivityID == 0 && len(m.Catalog.Activities) > 0 {
		d.ActivityID = m.Catalog.Activities[0].ID
	}
	v.Column().FillWidth().Background(theme.Faint).Border(1, theme.Border).Radius(10).Pad(14).Gap(10).Children(func() {
		components.Row(func() {
			components.Title(fmt.Sprintf("登记工时 · #%d", x.ID))
			v.Spacer()
			if components.Hand(components.LabelButton("收起", "收起工时").Ghost().Disabled(d.Submitting)).Clicked() {
				m.CloseTimeEntry(x.ID)
			}
		})

		v.Row().FillWidth().Gap(12).Items(v.End).Children(func() {
			v.Column().Width(180).Shrink(0).Gap(4).Children(func() {
				components.Small("耗时（如 1.5 或 1:30）")
				v.TextField(&d.Hours, "工时输入", "例如 1.5 或 1:30").FillWidth()
			})
			v.Column().Width(160).Shrink(0).Gap(4).Children(func() {
				components.Small("日期")
				m.datePicker("time:spent", "工时日期", &d.SpentOn, "选择日期", false, false)
			})
			v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
				components.Small("活动")
				selectRef("工时活动", &d.ActivityID, m.Catalog.Activities, false, "选择活动", len(m.Catalog.Activities) == 0)
			})
		})

		if strings.TrimSpace(d.Hours) != "" {
			if hrs, err := workbench.ParseHours(d.Hours); err == nil {
				v.Text(fmt.Sprintf("= %.2g h", hrs)).FontSize(12).Bold().Color(theme.Success)
			} else {
				v.Text(err.Error()).FontSize(12).Color(theme.Warn)
			}
		}

		v.Column().FillWidth().Gap(4).Children(func() {
			components.Small("备注")
			v.TextField(&d.Comments, "工时备注", "填写工作内容说明").FillWidth()
		})

		if d.Err != "" {
			v.Wrap(d.Err).FillWidth().Color(theme.Warn)
		}

		components.Row(func() {
			v.Spacer()
			if components.Hand(components.LabelButton("取消", "取消工时").Outline().Disabled(d.Submitting)).Clicked() {
				m.CloseTimeEntry(x.ID)
			}
			submitTxt := "提交工时"
			if d.Submitting {
				submitTxt = "提交中…"
			}
			if components.Hand(components.LabelButton(submitTxt, "提交工时").Primary().Disabled(d.Submitting)).Clicked() {
				m.SubmitTimeEntry(x.ID)
			}
		})
	})
}
