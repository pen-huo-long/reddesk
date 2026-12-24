package ui

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/vivaui/viva/app"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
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

func (m *model) newIssueContext(projectID int) richContext {
	baseURL := m.Base
	if c := m.MediaClient(); c != nil {
		baseURL = c.Base()
	}
	proj := ""
	for _, p := range m.Catalog.Projects {
		if p.ID == projectID && p.Identifier != "" {
			proj = p.Identifier
			break
		}
	}
	if proj == "" && projectID > 0 {
		proj = strconv.Itoa(projectID)
	}
	return richContext{
		baseURL:       baseURL,
		project:       proj,
		allowMarkdown: enableMarkdownSyntax,
		issueRefs:     m.IssueRefs,
		issueRefVer:   m.IssueRefVer,
		userLogins:    m.UserLogins,
		userVer:       m.UserVer,
		dark:          theme.Dark,
	}
}

func (m *model) newIssueView() {
	m.lastContentKey = "new"
	d := m.NewIssue
	if d == nil {
		return
	}
	if d.ProjectID == 0 && len(m.Catalog.Projects) > 0 {
		m.SetNewIssueProject(m.DefaultNewProjectID())
	}
	if d.TrackerID == 0 && len(m.Catalog.Trackers) > 0 {
		m.SetNewIssueTracker(m.Catalog.Trackers[0].ID)
	}
	if d.StatusID == 0 {
		d.StatusID = m.DefaultNewStatusID()
	}
	if d.PriorityID == 0 {
		d.PriorityID = m.DefaultNewPriorityID()
	}
	m.SyncNewIssueCustomFields()
	if m.newProjectExpanded == nil {
		m.newProjectExpanded = make(map[int]bool)
	}

	if m.newPreviewState == nil {
		m.newPreviewState = &tabViewState{tab: "详情", scrollOffset: make(map[string]float32), openAttachments: make(map[int]bool)}
	}
	if m.newPreviewState.read.docs == nil {
		m.newPreviewState.read.reset(m.updates.ctx)
	}
	editorCtx := m.newIssueContext(d.ProjectID)
	m.newPreviewState.read.beginFrame()
	defer m.newPreviewState.read.endFrame()
	editorCtx.localImages, editorCtx.localVer = workbench.LocalImages(d.Attachments)

	trackerRefs := m.ProjectCatalog.Trackers
	if len(trackerRefs) == 0 {
		trackerRefs = m.Catalog.Trackers
	}

	v.Column().Disabled(d.Submitting).Fill().PadX(28).PadY(18).Gap(12).Children(func() {
		components.Row(func() {
			title := "新建工单"
			if d.ParentID > 0 {
				title = fmt.Sprintf("新建子任务 · 父任务 #%d %s", d.ParentID, d.ParentTitle)
			}
			v.Text(title).FontSize(20).Bold().Color(theme.Accent).Ellipsis().Basis(0).Grow(1)
			if components.Hand(components.LabelButton("取消", "取消新建").Outline().Disabled(d.Submitting)).Clicked() {
				m.CloseNewIssue()
			}
		})
		v.Divider()

		cols := formGridCols(v.PageBounds().Width)
		v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12).Gap(10).Children(func() {
			v.Column().FillWidth().MaxWidth(1240).Gap(10).Children(func() {
				// 顶部核心属性：项目、跟踪、状态、优先级
				statusChoices := d.AllowedStatuses
				if len(statusChoices) == 0 {
					statusChoices = m.Catalog.Statuses
				}
				coreCells := []formGridCell{
					{span: 1, render: func() {
						components.Small("项目 *")
						m.projectPicker("新建项目", &m.newProjectOpen, &m.newProjectSearch, m.newProjectExpanded, d.ProjectID, m.Catalog.Projects, len(m.Catalog.Projects) == 0, func(projID int) {
							if projID != d.ProjectID {
								m.SetNewIssueProject(projID)
							}
						})
					}},
					{span: 1, render: func() {
						components.Small("跟踪 *")
						trackerID := d.TrackerID
						selectRef("新建跟踪", &trackerID, trackerRefs, false, "选择跟踪", len(trackerRefs) == 0)
						if trackerID != d.TrackerID {
							m.SetNewIssueTracker(trackerID)
						}
					}},
					{span: 1, render: func() {
						components.Small("状态 *")
						statusID := d.StatusID
						selectRef("新建状态", &statusID, statusChoices, false, "选择状态", len(statusChoices) == 0)
						if statusID != d.StatusID {
							d.StatusID = statusID
							d.StatusUserEdited = true
						}
					}},
					{span: 1, render: func() {
						components.Small("优先级 *")
						selectRef("新建优先级", &d.PriorityID, m.Catalog.Priorities, false, "选择优先级", len(m.Catalog.Priorities) == 0)
					}},
				}
				renderFormGrid(cols, coreCells)

				// 主题
				v.Column().FillWidth().Gap(4).Children(func() {
					components.Small("主题 *")
					v.TextField(&d.Subject, "新建标题", "输入工单主题").FillWidth()
				})

				// 描述（Textile 工具栏 + 编辑/预览/编辑+预览 + 剪贴板粘贴上传）
				if len(d.CoreFields) == 0 || d.CoreFields["description"] || d.Description != "" {
					v.Column().FillWidth().Gap(4).Children(func() {
						components.Small("描述")
						m.richEditor(richEditorConfig{
							ID:          "新建描述",
							FieldLabel:  "新建描述",
							Placeholder: "输入工单描述，支持 Textile 语法；可直接粘贴截图或文件上传…",
							Text:        &d.Description,
							Mode:        &d.DescMode,
							Height:      132,
							State:       m.newPreviewState,
							Ctx:         editorCtx,
							OnPasteFiles: func(paths []string) {
								m.AddNewIssueFiles(paths)
							},
							OnPasteImage: func(filename string, data []byte) {
								m.AddNewIssueBytes(filename, data)
							},
						})
					})
				}

				m.renderGroupedAttributes(groupedAttrConfig{
					prefix:         "新建",
					cfPrefix:       "新建字段 ",
					datePrefix:     "new",
					cols:           cols,
					assigneeOpen:   &m.newAssigneeOpen,
					assigneeSearch: &m.newAssigneeSearch,
					assigneeID:     &d.AssignedToID,
					versionID:      &d.VersionID,
					categoryID:     &d.CategoryID,
					parentText:     &d.ParentText,
					start:          &d.Start,
					due:            &d.Due,
					estimate:       &d.Estimate,
					progress:       &d.Progress,
					coreFields:     d.CoreFields,
					requiredCore:   d.RequiredCore,
					customFields:   d.CustomFields,
				})

				components.Row(func() {
					if components.Hand(components.LabelButton("添加附件", "添加新建附件").Outline().Disabled(d.Submitting)).Clicked() {
						m.pickNewIssueFiles()
					}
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
									if components.Hand(components.LabelButton("重试", "重试新建附件 "+att.Filename).Outline()).Clicked() {
										m.RetryNewIssueAttachment(att.ID)
									}
								default:
									v.Text("已就绪").FontSize(12).Color(theme.Success)
								}
								if components.Hand(components.LabelButton("移除", "移除新建附件 "+att.Filename).Ghost().Disabled(d.Submitting)).Clicked() {
									m.RemoveNewIssueAttachment(att.ID)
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
			if components.Hand(components.LabelButton(createLabel, "创建工单").Primary().Disabled(d.Submitting || d.Uploading())).Clicked() {
				m.SubmitNewIssue()
			}
		})
	})
}
