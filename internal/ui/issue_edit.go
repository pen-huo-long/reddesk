package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

func selectRef(label string, val *int, refs []r.Ref, allowEmpty bool, emptyLabel string, disabled bool) {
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
		names[*val] = fmt.Sprintf("#%d", *val)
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
	v.Column().Basis(0).Grow(1).FillWidth().Background(theme.Faint).Border(1, theme.Border).Radius(10).Pad(14).Gap(10).Children(func() {
		components.Row(func() {
			components.Title(fmt.Sprintf("编辑工单 · #%d", x.ID))
			v.Spacer()
			if components.Hand(v.Button("收起").Ghost().Disabled(d.Submitting).Label("收起编辑")).Clicked() {
				m.CloseIssueEdit(x.ID)
			}
		})

		if d.Conflict != nil {
			ci := d.Conflict.Issue
			v.Column().FillWidth().Background(gfx.RGB(254, 249, 195)).Border(1, gfx.RGB(217, 119, 6)).Radius(8).Pad(10).Gap(6).Children(func() {
				v.Text("检测到并发修改（服务器已更新于 " + date(d.Conflict.ActualUpdated) + "）").Bold().Color(gfx.RGB(146, 64, 14))
				components.Small(fmt.Sprintf("最新状态：%s · 指派：%s · 优先级：%s · 完成度：%d%%", ci.Status.Name, ci.Assignee.Name, ci.Priority.Name, ci.Progress))
				components.Small("最新标题：" + ci.Subject)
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

		v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(10).Gap(10).Children(func() {
			v.Column().FillWidth().Gap(4).Children(func() {
				components.Small("标题")
				v.TextField(&d.Subject, "编辑标题", "输入工单标题").FillWidth()
			})

			v.Row().FillWidth().Gap(12).Children(func() {
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					if len(x.Allowed) == 0 {
						components.Small("状态（未返回允许状态）")
						selectRef("编辑状态", &d.StatusID, []r.Ref{x.Status}, false, x.Status.Name, true)
					} else {
						components.Small("状态")
						selectRef("编辑状态", &d.StatusID, x.Allowed, false, "选择状态", false)
					}
				})
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("指派给")
					selectRef("编辑指派给", &d.AssignedToID, m.ProjectCatalog.Members, true, "未指派", false)
				})
			})

			v.Row().FillWidth().Gap(12).Children(func() {
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("类型")
					selectRef("编辑类型", &d.TrackerID, m.Catalog.Trackers, false, x.Tracker.Name, len(m.Catalog.Trackers) == 0)
				})
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("优先级")
					selectRef("编辑优先级", &d.PriorityID, m.Catalog.Priorities, false, x.Priority.Name, len(m.Catalog.Priorities) == 0)
				})
			})

			v.Row().FillWidth().Gap(12).Children(func() {
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("目标版本")
					selectRef("编辑目标版本", &d.VersionID, m.ProjectCatalog.Versions, true, "无", false)
				})
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("类别")
					selectRef("编辑类别", &d.CategoryID, m.ProjectCatalog.Categories, true, "无", false)
				})
			})

			v.Row().FillWidth().Gap(12).Children(func() {
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("完成度")
					percents := []int{0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
					if !slices.Contains(percents, d.Progress) {
						percents = append(percents, d.Progress)
						slices.Sort(percents)
					}
					v.Select(&d.Progress, percents, func(p int) string {
						return fmt.Sprintf("%d%%", p)
					}).Label("编辑完成度").FillWidth()
				})
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("预估工时 (h)")
					v.TextField(&d.Estimate, "编辑预估工时", "如 4 或 1.5").FillWidth()
				})
			})

			v.Row().FillWidth().Gap(12).Children(func() {
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("开始日期")
					v.TextField(&d.Start, "编辑开始日期", "YYYY-MM-DD").FillWidth()
				})
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("截止日期")
					v.TextField(&d.Due, "编辑截止日期", "YYYY-MM-DD").FillWidth()
				})
			})

			v.Column().FillWidth().Gap(4).Children(func() {
				components.Small("描述")
				v.TextArea(&d.Description, "编辑描述", "工单描述…").FillWidth().Height(96)
			})

			v.Column().FillWidth().Gap(4).Children(func() {
				components.Small("变更说明（可选）")
				v.TextArea(&d.Notes, "变更说明", "可选：附带说明此次变更原因…").FillWidth().Height(64)
			})

			components.Row(func() {
				if components.Hand(v.Button("添加附件").Outline().Disabled(d.Submitting).Label("添加编辑附件")).Clicked() {
					m.pickEditFiles(x.ID)
				}
				v.Checkbox(&d.PrivateNotes, "私有备注")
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
								if components.Hand(v.Button("重试").Outline().Label("重试编辑附件 " + att.Filename)).Clicked() {
									m.RetryEditAttachment(x.ID, att.ID)
								}
							default:
								v.Text("已就绪").FontSize(12).Color(theme.Success)
							}
							if components.Hand(v.Button("移除").Ghost().Disabled(d.Submitting).Label("移除编辑附件 " + att.Filename)).Clicked() {
								m.RemoveEditAttachment(x.ID, att.ID)
							}
						})
					}
				})
			}
		})

		if d.Err != "" {
			v.Wrap(d.Err).FillWidth().Color(theme.Warn)
		}

		components.Row(func() {
			v.Spacer()
			if components.Hand(v.Button("取消").Outline().Disabled(d.Submitting).Label("取消编辑")).Clicked() {
				m.CloseIssueEdit(x.ID)
			}
			saveLabel := "保存修改"
			if d.Submitting {
				saveLabel = "保存中…"
			} else if d.Uploading() {
				saveLabel = "上传中…"
			}
			if components.Hand(v.Button(saveLabel).Primary().Disabled(d.Submitting || d.Uploading()).Label("保存修改")).Clicked() {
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
			if components.Hand(v.Button("收起").Ghost().Disabled(d.Submitting).Label("收起工时")).Clicked() {
				m.CloseTimeEntry(x.ID)
			}
		})

		v.Row().FillWidth().Gap(12).Items(v.End).Children(func() {
			v.Column().Width(180).Shrink(0).Gap(4).Children(func() {
				components.Small("耗时（如 1.5 或 1:30）")
				v.TextField(&d.Hours, "工时输入", "例如 1.5 或 1:30").FillWidth()
			})
			v.Column().Width(150).Shrink(0).Gap(4).Children(func() {
				components.Small("日期")
				v.TextField(&d.SpentOn, "工时日期", "YYYY-MM-DD").FillWidth()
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
			if components.Hand(v.Button("取消").Outline().Disabled(d.Submitting).Label("取消工时")).Clicked() {
				m.CloseTimeEntry(x.ID)
			}
			submitTxt := "提交工时"
			if d.Submitting {
				submitTxt = "提交中…"
			}
			if components.Hand(v.Button(submitTxt).Primary().Disabled(d.Submitting).Label("提交工时")).Clicked() {
				m.SubmitTimeEntry(x.ID)
			}
		})
	})
}
