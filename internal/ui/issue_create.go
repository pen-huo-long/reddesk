package ui

import (
	"errors"
	"fmt"

	"github.com/vivaui/viva/app"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

func (m *model) pickNewIssueFiles() {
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
				if m.Connected() && m.NewIssue != nil {
					m.NewIssue.Err = "打开文件选择器失败：" + err.Error()
				}
			})
			return
		}
		if len(paths) == 0 {
			return
		}
		post(func() {
			if m.Connected() {
				m.AddNewIssueFiles(paths)
			}
		})
	}()
}

func (m *model) newIssueView() {
	d := m.NewIssue
	if d == nil {
		return
	}
	if d.ProjectID == 0 && len(m.Catalog.Projects) > 0 {
		m.SetNewIssueProject(m.Catalog.Projects[0].ID)
	}
	if d.TrackerID == 0 && len(m.Catalog.Trackers) > 0 {
		d.TrackerID = m.Catalog.Trackers[0].ID
	}
	if d.StatusID == 0 && len(m.Catalog.Statuses) > 0 {
		d.StatusID = m.Catalog.Statuses[0].ID
	}
	if d.PriorityID == 0 && len(m.Catalog.Priorities) > 0 {
		d.PriorityID = m.Catalog.Priorities[0].ID
	}
	v.Column().Fill().PadX(28).PadY(18).Gap(12).Children(func() {
		components.Row(func() {
			title := "新建工单"
			if d.ParentID > 0 {
				title = fmt.Sprintf("新建子任务 · 父任务 #%d %s", d.ParentID, d.ParentTitle)
			}
			v.Text(title).FontSize(20).Bold().Color(theme.Accent).Ellipsis().Basis(0).Grow(1)
			if components.Hand(v.Button("取消").Outline().Disabled(d.Submitting).Label("取消新建")).Clicked() {
				m.CloseNewIssue()
			}
		})
		v.Divider()

		v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12).Gap(10).Children(func() {
			v.Row().FillWidth().Gap(12).Children(func() {
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("项目")
					projID := d.ProjectID
					selectRef("新建项目", &projID, m.Catalog.Projects, false, "选择项目", len(m.Catalog.Projects) == 0)
					if projID != d.ProjectID {
						m.SetNewIssueProject(projID)
					}
				})
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("类型")
					selectRef("新建类型", &d.TrackerID, m.Catalog.Trackers, false, "选择类型", len(m.Catalog.Trackers) == 0)
				})
			})

			v.Column().FillWidth().Gap(4).Children(func() {
				components.Small("标题")
				v.TextField(&d.Subject, "新建标题", "输入工单标题").FillWidth()
			})

			v.Row().FillWidth().Gap(12).Children(func() {
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("状态")
					selectRef("新建状态", &d.StatusID, m.Catalog.Statuses, false, "选择状态", len(m.Catalog.Statuses) == 0)
				})
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("优先级")
					selectRef("新建优先级", &d.PriorityID, m.Catalog.Priorities, false, "选择优先级", len(m.Catalog.Priorities) == 0)
				})
			})

			v.Row().FillWidth().Gap(12).Children(func() {
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("指派给")
					selectRef("新建指派给", &d.AssignedToID, m.ProjectCatalog.Members, true, "未指派", false)
				})
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("目标版本")
					selectRef("新建目标版本", &d.VersionID, m.ProjectCatalog.Versions, true, "无", false)
				})
			})

			v.Row().FillWidth().Gap(12).Children(func() {
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("类别")
					selectRef("新建类别", &d.CategoryID, m.ProjectCatalog.Categories, true, "无", false)
				})
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("完成度")
					percents := []int{0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
					v.Select(&d.Progress, percents, func(p int) string {
						return fmt.Sprintf("%d%%", p)
					}).Label("新建完成度").FillWidth()
				})
			})

			v.Row().FillWidth().Gap(12).Children(func() {
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("开始日期")
					v.TextField(&d.Start, "新建开始日期", "YYYY-MM-DD").FillWidth()
				})
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("截止日期")
					v.TextField(&d.Due, "新建截止日期", "YYYY-MM-DD").FillWidth()
				})
				v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
					components.Small("预估工时 (h)")
					v.TextField(&d.Estimate, "新建预估工时", "如 4 或 1.5").FillWidth()
				})
			})

			v.Column().FillWidth().Gap(4).Children(func() {
				components.Small("描述")
				v.TextArea(&d.Description, "新建描述", "输入工单描述，支持 Markdown 与常用 Textile…").FillWidth().Height(130)
			})

			components.Row(func() {
				if components.Hand(v.Button("添加附件").Outline().Disabled(d.Submitting).Label("添加新建附件")).Clicked() {
					m.pickNewIssueFiles()
				}
				v.Checkbox(&d.Private, "私有工单")
			})

			if len(d.Attachments) > 0 {
				v.Column().FillWidth().Gap(6).Children(func() {
					for _, att := range d.Attachments {
						v.Key(fmt.Sprintf("new-att-%d", att.ID))
						v.Row().FillWidth().Background(theme.Faint).Radius(6).PadX(10).PadY(6).Items(v.Center).Gap(8).Children(func() {
							v.Text(att.Filename).Bold().Ellipsis().Basis(0).Grow(1)
							if sz := formatDraftBytes(att.Size); sz != "" {
								components.Small(sz)
							}
							switch {
							case att.Uploading:
								components.Small("上传中…")
							case att.Err != "":
								v.Text(att.Err).FontSize(12).Color(theme.Warn)
								if components.Hand(v.Button("重试").Outline().Label("重试新建附件 " + att.Filename)).Clicked() {
									m.RetryNewIssueAttachment(att.ID)
								}
							default:
								v.Text("已就绪").FontSize(12).Color(theme.Success)
							}
							if components.Hand(v.Button("移除").Ghost().Disabled(d.Submitting).Label("移除新建附件 " + att.Filename)).Clicked() {
								m.RemoveNewIssueAttachment(att.ID)
							}
						})
					}
				})
			}
		})

		if d.Err != "" {
			v.Wrap(d.Err).FillWidth().Color(theme.Warn)
		}

		v.Divider()
		components.Row(func() {
			v.Spacer()
			if components.Hand(v.Button("取消").Outline().Disabled(d.Submitting)).Clicked() {
				m.CloseNewIssue()
			}
			createLabel := "创建工单"
			if d.Submitting {
				createLabel = "创建中…"
			} else if d.Uploading() {
				createLabel = "上传中…"
			}
			if components.Hand(v.Button(createLabel).Primary().Disabled(d.Submitting || d.Uploading()).Label("创建工单")).Clicked() {
				m.SubmitNewIssue()
			}
		})
	})
}
