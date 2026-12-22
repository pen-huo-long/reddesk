package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

func (m *model) gitlabListerModalView() {
	st := m.GitLabLister
	if st == nil || !st.Open {
		return
	}
	if v.Shortcut(0, "escape") {
		m.CloseGitLabLister()
		return
	}
	vp := v.PageBounds()
	modalW := min(float32(940), max(vp.Width-48, 560))
	modalH := min(float32(600), max(vp.Height-64, 340))
	scrimColor := gfx.RGBA(15, 23, 42, 0.34)
	if theme.Dark {
		scrimColor = gfx.RGBA(0, 0, 0, 0.56)
	}

	var curIssue r.Issue
	if t := m.ActiveTab(); t != nil && t.Issue.ID == st.IssueID {
		curIssue = t.Issue
	} else {
		curIssue.ID = st.IssueID
	}

	v.Overlay(v.OverlaySpec{Band: v.LayerPaneChrome, Bounds: vp}).Children(func() {
		v.Stack().Fill().Children(func() {
			scrim := v.ButtonBase("关闭关联 MR 弹窗").Fill().Background(scrimColor)
			if n := scrim.N(); !n.ID.IsZero() {
				scrim = scrim.HitWith(n.ID, n.Label, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true, SkipTab: true})
			}
			if scrim.Clicked() {
				m.CloseGitLabLister()
				return
			}

			v.Column().Fill().Items(v.Center).Justify(v.Center).Children(func() {
				card := v.Column().Width(modalW).Height(modalH).Background(theme.White).Radius(12).Shadow(gfx.ShadowLG).
					PadX(20).PadY(16).Gap(12).Draw(func(d *v.DrawContext) {
					d.Canvas.Block(d.Rect)
				})
				card.Children(func() {
					// 顶部标题栏
					v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
						v.Text(fmt.Sprintf("关联 MR  #%d", st.IssueID)).FontSize(16).Bold().Color(theme.Text)
						if !st.FetchedAt.IsZero() {
							components.Small("缓存于 " + st.FetchedAt.Format("15:04:05"))
						}
						v.Spacer()
						if detailIconAction(detailRefreshIcon, "刷新关联 MR", st.Loading).Clicked() {
							m.OpenGitLabLister(curIssue, true)
						}
						if components.Hand(components.LabelButton("设置", "打开 GitLab 设置").Ghost().Height(28).PadX(8)).Clicked() {
							m.CloseGitLabLister()
							m.updates.modalOpen = false
							m.updates.settingsOpen = true
							m.updates.settingsTab = "gitlab"
							m.glEditLoaded = false
							return
						}
						closeBtn := components.IconButton(components.IconButtonSpec{
							Label:     "关闭关联 MR",
							Icon:      tabCloseIcon,
							Size:      28,
							IconSize:  14,
							Bg:        theme.White,
							HoverBg:   theme.Hover,
							PressBg:   theme.Press,
							Ink:       theme.InkMuted,
							SkipFocus: true,
						})
						if closeBtn.Clicked() {
							m.CloseGitLabLister()
							return
						}
					})

					if st.Loading {
						v.Column().Basis(0).Grow(1).FillWidth().Items(v.Center).Justify(v.Center).Children(func() {
							components.Small("正在从 GitLab 加载主任务与子任务关联 MR…")
						})
						return
					}

					// 认证或未配置引导
					if st.AuthErrStatus != 0 || !m.GitLabConfigured() {
						v.Column().Basis(0).Grow(1).FillWidth().Items(v.Center).Justify(v.Center).Gap(12).Children(func() {
							title := "需要配置 GitLab"
							desc := st.Err
							switch st.AuthErrStatus {
							case 401:
								title = "GitLab 认证失败 (401)"
								desc = "已保存的令牌可能无效、过期或缺少权限。请前往设置更新个人访问令牌。"
							case 403:
								title = "GitLab 权限不足 (403)"
								desc = "当前账号或令牌无权访问该项目合并请求，请提供具有 read_api 或 api 范围的令牌。"
							case 404:
								title = "GitLab 项目未找到或无权限 (404)"
								desc = "请检查默认项目 ID / 路径是否正确，或当前令牌是否有权访问。"
							}
							v.Text(title).FontSize(15).Bold().Color(theme.Warn)
							if desc != "" {
								v.Wrap(desc).Width(480).Muted()
							}
							components.Row(func() {
								if components.Hand(v.Button("前往 GitLab 设置")).Clicked() {
									m.CloseGitLabLister()
									m.updates.modalOpen = false
									m.updates.settingsOpen = true
									m.updates.settingsTab = "gitlab"
									m.glEditLoaded = false
								}
								if components.Secondary("重试") {
									m.OpenGitLabLister(curIssue, true)
								}
							})
						})
						return
					}

					if st.Err != "" {
						v.Text("错误：" + st.Err).FontSize(12).Color(theme.Warn)
					}

					if st.Stats["total"] == 0 {
						var ids []string
						for _, it := range st.Issues {
							ids = append(ids, fmt.Sprintf("#%d", it.ID))
						}
						v.Column().Basis(0).Grow(1).FillWidth().Items(v.Center).Justify(v.Center).Gap(6).Children(func() {
							v.Text("未找到关联的 MR").FontSize(14).Bold()
							components.Small("已搜索工单：" + strings.Join(ids, ", "))
						})
						return
					}

					// 顶部状态统计筛选条
					v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
						renderListerStateBtn := func(stateKey, label string) {
							active := st.StateFilter == stateKey
							bg, fg := mrStateColors(stateKey)
							if stateKey == "total" {
								bg, fg = theme.Faint, theme.Text
							}
							border := gfx.Color{}
							if active {
								border = theme.Accent
							}
							b := v.ButtonBase("筛选状态 "+label).Background(bg).Radius(10).PadX(10).PadY(4).Border(2, border)
							btn := components.Hoverable(b, theme.Hover, theme.Press).Children(func() {
								v.Text(label).FontSize(12).Bold().Color(fg)
							})
							if btn.Clicked() {
								st.StateFilter = stateKey
								if stateKey != "opened" {
									st.SubFilter = ""
								}
								st.SortKey = "updated_at"
								st.SortAsc = false
							}
						}
						renderListerStateBtn("total", fmt.Sprintf("全部 %d", st.Stats["total"]))
						for _, key := range []string{"opened", "merged", "closed", "locked"} {
							if c := st.Stats[key]; c > 0 {
								renderListerStateBtn(key, fmt.Sprintf("%s %d", gitlab.MRStateText(key), c))
							}
						}
					})
					v.Divider()

					// 列表内容区
					v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(8).Children(func() {
						if st.StateFilter == "total" {
							m.renderListerGroupedView(st)
							return
						}
						m.renderListerTableView(st)
					})
				})
			})
		})
	})
}

func (m *model) renderListerGroupedView(st *workbench.GitLabListerState) {
	now := time.Now()
	v.Column().FillWidth().Gap(12).Children(func() {
		for _, it := range st.Issues {
			mrs := st.MRsByIssue[it.ID]
			if len(mrs) == 0 {
				continue
			}
			issueItem := it
			v.Column().FillWidth().Background(theme.Faint).Radius(8).Pad(10).Gap(6).Children(func() {
				header := fmt.Sprintf("#%d %s", issueItem.ID, issueItem.Title)
				if strings.Contains(issueItem.Title, fmt.Sprintf("%d", issueItem.ID)) {
					header = fmt.Sprintf("#%d", issueItem.ID)
				}
				hBtn := components.Hand(components.LabelButton(header, fmt.Sprintf("打开工单 #%d", issueItem.ID)).Ghost().Height(24).PadX(4))
				if hBtn.Clicked() {
					m.CloseGitLabLister()
					m.navigateToRow(r.Row{ID: issueItem.ID, Title: issueItem.Title}, true)
					return
				}
				for idx, mr := range mrs {
					mrCopy := mr
					v.Key(fmt.Sprintf("lister-grp-%d-%d-%d", issueItem.ID, mrCopy.ID, idx))
					v.Row().FillWidth().Background(theme.White).Radius(6).PadX(10).PadY(5).Items(v.Center).Gap(8).Children(func() {
						renderMRBadge(gitlab.MRStateText(mrCopy.State), mrCopy.State)
						if mrCopy.Draft {
							renderMRBadge("Draft", "locked")
						}
						btn := components.Hoverable(
							v.ButtonBase("打开 "+mrCopy.SourceBranch).Basis(0).Grow(1).Radius(4).PadX(4).PadY(1).Tooltip(mrCopy.Title),
							theme.Hover, theme.Press,
						).Children(func() {
							v.Text(mrCopy.SourceBranch).FontSize(13).Color(theme.Accent).Ellipsis()
						})
						if btn.Clicked() && mrCopy.WebURL != "" {
							m.openExternal(mrCopy.WebURL)
						}
						m.copyBranchWithFeedback(mrCopy.SourceBranch, fmt.Sprintf("复制分组分支 %d-%d", issueItem.ID, mrCopy.ID))
						m.renderMRPipelineBadge(fmt.Sprintf("打开分组流水线 %d-%d", issueItem.ID, mrCopy.ID), mrCopy)
						renderMetaTip(fmt.Sprintf("lister-grp-cr-%d-%d", issueItem.ID, mrCopy.ID), "创建: "+gitlab.FormatRelativeTime(mrCopy.CreatedAt, now), gitlab.FormatDateTime(mrCopy.CreatedAt), theme.InkMuted, false)
						renderMetaTip(fmt.Sprintf("lister-grp-up-%d-%d", issueItem.ID, mrCopy.ID), "更新: "+gitlab.FormatRelativeTime(mrCopy.UpdatedAt, now), gitlab.FormatDateTime(mrCopy.UpdatedAt), theme.InkMuted, false)
						renderMetaTip(fmt.Sprintf("lister-grp-notes-%d-%d", issueItem.ID, mrCopy.ID), fmt.Sprintf("%d", mrCopy.UserNotesCount), fmt.Sprintf("%d 条评论", mrCopy.UserNotesCount), theme.InkMuted, false)
						if !mrCopy.BlockingDiscussionsResolved {
							renderMetaTip(fmt.Sprintf("lister-grp-disc-%d-%d", issueItem.ID, mrCopy.ID), "!", "有未解决的评论", theme.WarnPanelBorder, true)
						}
						if mrCopy.State == "merged" {
							if dur := gitlab.FormatMergeDuration(mrCopy.CreatedAt, mrCopy.MergedAt); dur != "" {
								v.Text("用时 " + dur).FontSize(11).Muted().Shrink(0)
							}
						}
					})
				}
			})
		}
	})
}

func (m *model) renderListerTableView(st *workbench.GitLabListerState) {
	now := time.Now()
	var openedMRs []gitlab.MergeRequest
	var filtered []gitlab.MergeRequest
	mergeableCount := 0
	unresolvedCount := 0
	for _, mr := range st.AllMRs {
		if mr.State == "opened" {
			openedMRs = append(openedMRs, mr)
			if gitlab.IsMergeable(mr) {
				mergeableCount++
			}
			if gitlab.IsUnresolved(mr) {
				unresolvedCount++
			}
		}
		if mr.State != st.StateFilter {
			continue
		}
		if st.StateFilter == "opened" {
			if st.SubFilter == "mergeable" && !gitlab.IsMergeable(mr) {
				continue
			}
			if st.SubFilter == "unresolved" && !gitlab.IsUnresolved(mr) {
				continue
			}
		}
		filtered = append(filtered, mr)
	}
	gitlab.SortMRsByTime(filtered, st.SortKey, st.SortAsc)

	v.Column().FillWidth().Gap(8).Children(func() {
		if st.StateFilter == "opened" {
			v.Column().FillWidth().Background(theme.Faint).Radius(6).PadX(10).PadY(6).Gap(4).Children(func() {
				v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
					renderSubBtn := func(key, text string) {
						active := st.SubFilter == key
						bg := theme.White
						border := theme.Border
						if active {
							bg = theme.Blue
							border = theme.Accent
						}
						b := components.Hoverable(
							v.ButtonBase("二级筛选 "+text).Background(bg).Border(1, border).Radius(6).PadX(8).PadY(3),
							theme.Hover, theme.Press,
						).Children(func() {
							v.Text(text).FontSize(12).Bold().Color(theme.Text)
						})
						if b.Clicked() {
							st.SubFilter = key
						}
					}
					renderSubBtn("mergeable", fmt.Sprintf("可合并 (%d)", mergeableCount))
					renderSubBtn("unresolved", fmt.Sprintf("评论未解决 (%d)", unresolvedCount))
					if st.SubFilter != "" {
						if components.Hand(components.LabelButton("清除", "清除二级筛选").Ghost().Height(24).PadX(6)).Clicked() {
							st.SubFilter = ""
						}
					}
				})
				if st.SubFilter == "mergeable" || st.SubFilter == "unresolved" {
					v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
						desc := "已指派处理人、非 DRAFT 且所有评论已解决的 MR"
						exportText := ""
						if st.SubFilter == "mergeable" {
							exportText = gitlab.FormatMergeableExport(openedMRs)
						} else {
							desc = "有评论意见未解决，待作者处理的 MR"
							exportText = gitlab.FormatUnresolvedExport(openedMRs)
						}
						components.Small(desc)
						if exportText != "" {
							btnText := "导出"
							if m.listerExportMsg != "" && time.Now().Before(m.listerExportUntil) {
								btnText = m.listerExportMsg
							}
							if components.Hand(components.LabelButton(btnText, "导出 MR 列表").Ghost().Height(22).PadX(6)).Clicked() {
								if v.SetClipboardText(exportText) == nil {
									m.listerExportMsg = "已复制!"
									m.listerExportUntil = time.Now().Add(2 * time.Second)
									if c := v.Canvas(); c != nil {
										c.RequestFrameIn(2100 * time.Millisecond)
									}
								} else {
									m.Message = "复制 MR 列表失败"
								}
							}
						}
					})
				}
			})
		}

		if len(filtered) == 0 {
			v.Row().FillWidth().Pad(16).Justify(v.Center).Children(func() {
				components.Small("没有找到匹配的 MR")
			})
			return
		}

		isMerged := st.StateFilter == "merged"
		sortIndicator := func(key string) string {
			if st.SortKey != key {
				return ""
			}
			if st.SortAsc {
				return " ▲"
			}
			return " ▼"
		}
		toggleSort := func(key string) {
			if st.SortKey == key {
				st.SortAsc = !st.SortAsc
			} else {
				st.SortKey = key
				st.SortAsc = false
			}
		}

		// 表头
		v.Row().FillWidth().PadX(10).PadY(5).Background(theme.Faint).Radius(6).Items(v.Center).Gap(8).Children(func() {
			v.Text("分支").FontSize(12).Bold().Muted().Basis(0).Grow(1)
			v.Text("指派给").FontSize(12).Bold().Muted().Width(84).Shrink(0)
			v.Text("审核者").FontSize(12).Bold().Muted().Width(84).Shrink(0)
			if components.Hand(components.LabelButton("创建于"+sortIndicator("created_at"), "按创建时间排序").Ghost().Height(22).Width(86)).Clicked() {
				toggleSort("created_at")
			}
			if components.Hand(components.LabelButton("更新于"+sortIndicator("updated_at"), "按更新时间排序").Ghost().Height(22).Width(86)).Clicked() {
				toggleSort("updated_at")
			}
			if isMerged {
				v.Text("合并用时").FontSize(12).Bold().Muted().Width(78).Shrink(0)
			}
			v.Text("评论").FontSize(12).Bold().Muted().Width(54).Shrink(0)
		})

		for idx, mr := range filtered {
			mrCopy := mr
			v.Key(fmt.Sprintf("lister-row-%s-%d-%d", st.StateFilter, mrCopy.ID, idx))
			v.Row().FillWidth().PadX(10).PadY(6).Background(theme.White).Radius(6).Items(v.Center).Gap(8).Children(func() {
				v.Row().Basis(0).Grow(1).Items(v.Center).Gap(5).Children(func() {
					renderMRBadge(gitlab.MRStateText(mrCopy.State), mrCopy.State)
					if mrCopy.Draft {
						renderMRBadge("Draft", "locked")
					}
					btn := components.Hoverable(
						v.ButtonBase("打开表格 MR "+mrCopy.SourceBranch).Basis(0).Grow(1).Radius(4).PadX(4).PadY(1).Tooltip(mrCopy.Title),
						theme.Hover, theme.Press,
					).Children(func() {
						v.Text(mrCopy.SourceBranch).FontSize(12).Color(theme.Accent).Ellipsis()
					})
					if btn.Clicked() && mrCopy.WebURL != "" {
						m.openExternal(mrCopy.WebURL)
					}
					m.copyBranchWithFeedback(mrCopy.SourceBranch, fmt.Sprintf("复制表格分支 %d", mrCopy.ID))
					m.renderMRPipelineBadge(fmt.Sprintf("打开表格流水线 %d", mrCopy.ID), mrCopy)
				})
				assignee := mrCopy.AssigneeNames()
				if assignee == "" {
					assignee = "-"
				}
				v.Text(assignee).FontSize(12).Ellipsis().Width(84).Shrink(0)
				reviewer := mrCopy.ReviewerNames()
				if reviewer == "" {
					reviewer = "-"
				}
				v.Text(reviewer).FontSize(12).Muted().Ellipsis().Width(84).Shrink(0)
				v.Row().Width(86).Shrink(0).Items(v.Center).Children(func() {
					renderMetaTip(fmt.Sprintf("lister-row-cr-%d", mrCopy.ID), gitlab.FormatRelativeTime(mrCopy.CreatedAt, now), gitlab.FormatDateTime(mrCopy.CreatedAt), theme.InkMuted, false)
				})
				v.Row().Width(86).Shrink(0).Items(v.Center).Children(func() {
					renderMetaTip(fmt.Sprintf("lister-row-up-%d", mrCopy.ID), gitlab.FormatRelativeTime(mrCopy.UpdatedAt, now), gitlab.FormatDateTime(mrCopy.UpdatedAt), theme.InkMuted, false)
				})
				if isMerged {
					dur := gitlab.FormatMergeDuration(mrCopy.CreatedAt, mrCopy.MergedAt)
					if dur == "" {
						dur = "-"
					}
					v.Text(dur).FontSize(11).Muted().Width(78).Shrink(0)
				}
				v.Row().Width(54).Shrink(0).Items(v.Center).Gap(3).Children(func() {
					renderMetaTip(fmt.Sprintf("lister-row-notes-%d", mrCopy.ID), fmt.Sprintf("%d", mrCopy.UserNotesCount), fmt.Sprintf("%d 条评论", mrCopy.UserNotesCount), theme.InkMuted, false)
					if !mrCopy.BlockingDiscussionsResolved {
						renderMetaTip(fmt.Sprintf("lister-row-disc-%d", mrCopy.ID), "!", "有未解决的评论", theme.WarnPanelBorder, true)
					}
				})
			})
		}
	})
}
