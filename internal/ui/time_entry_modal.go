package ui

import (
	"fmt"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

func (m *model) timeEntryEditModalView() {
	ed := m.TimeEdit
	if ed == nil || !ed.Open {
		return
	}
	if ed.ActivityID == 0 && len(m.Catalog.Activities) > 0 {
		ed.ActivityID = m.Catalog.Activities[0].ID
	}
	busy := ed.Submitting || ed.Deleting
	if v.Shortcut(0, "escape") && !busy {
		if ed.ConfirmDelete {
			ed.ConfirmDelete = false
		} else {
			m.CloseTimeEntryEdit()
			return
		}
	}

	vp := v.PageBounds()
	modalW := min(float32(560), max(vp.Width-48, 380))
	scrimColor := gfx.RGBA(15, 23, 42, 0.34)
	if theme.Dark {
		scrimColor = gfx.RGBA(0, 0, 0, 0.56)
	}

	v.Overlay(v.OverlaySpec{Band: v.LayerPaneChrome, Bounds: vp}).Children(func() {
		v.Stack().Fill().Children(func() {
			scrim := v.ButtonBase("关闭编辑工时弹窗").Fill().Background(scrimColor)
			if n := scrim.N(); !n.ID.IsZero() {
				scrim = scrim.HitWith(n.ID, n.Label, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true, SkipTab: true})
			}
			if scrim.Clicked() && !busy {
				m.CloseTimeEntryEdit()
				return
			}

			v.Column().Fill().Items(v.Center).Justify(v.Center).Children(func() {
				card := v.Column().Width(modalW).Background(theme.White).Radius(12).Shadow(gfx.ShadowLG).
					PadX(22).PadY(18).Gap(14).Draw(func(d *v.DrawContext) {
					d.Canvas.Block(d.Rect)
				})
				card.Children(func() {
					// 顶部精简标题栏（无外框、无厚重分割线）
					v.Row().FillWidth().Items(v.Center).Children(func() {
						v.Text("编辑工时").FontSize(16).Bold().Color(theme.Text)
						v.Spacer()
						closeBtn := components.IconButton(components.IconButtonSpec{
							Label:     "关闭编辑工时",
							Icon:      tabCloseIcon,
							Size:      28,
							IconSize:  14,
							Bg:        theme.White,
							HoverBg:   theme.Hover,
							PressBg:   theme.Press,
							Ink:       theme.InkMuted,
							Disabled:  busy,
							SkipFocus: true,
						})
						if closeBtn.Clicked() {
							m.CloseTimeEntryEdit()
							return
						}
					})

					// 表单主体
					v.Column().FillWidth().Gap(12).Children(func() {
						// 问题（输入单号自动识别标题与所属项目）
						v.Row().FillWidth().Items(v.Center).Gap(10).Children(func() {
							v.Text("问题").FontSize(13).Color(theme.InkMuted).Width(42).Shrink(0)
							issueInput := ed.IssueText
							v.Key("time-edit-issue")
							v.TextField(&issueInput, "编辑工时问题", "单号如 12345").Width(124).Shrink(0).Disabled(busy)
							if issueInput != ed.IssueText {
								m.LookupTimeEditIssue(issueInput)
							}
							v.Row().Basis(0).Grow(1).Items(v.Center).Gap(6).Children(func() {
								switch {
								case ed.LookupBusy:
									components.Small("正在识别…")
								case ed.LookupErr != "":
									v.Text(ed.LookupErr).FontSize(12).Color(theme.Warn).Ellipsis().Basis(0).Grow(1)
								case ed.IssueID > 0:
									tag := fmt.Sprintf("#%d", ed.IssueID)
									if strings.TrimSpace(ed.IssueTracker) != "" {
										tag = fmt.Sprintf("%s #%d", ed.IssueTracker, ed.IssueID)
									}
									v.Text(tag).FontSize(13).Bold().Color(theme.Accent).Shrink(0)
									if strings.TrimSpace(ed.Subject) != "" {
										v.Text(ed.Subject).FontSize(13).Color(theme.Text).Ellipsis().Basis(0).Grow(1)
									}
								default:
									components.Small("未关联问题，留空保留原项目")
								}
							})
						})

						// 所属项目（由问题单号自动识别，只读展示，不再重复提供项目下拉框）
						v.Row().FillWidth().Items(v.Center).Gap(10).Children(func() {
							v.Text("项目").FontSize(13).Color(theme.InkMuted).Width(42).Shrink(0)
							proj := strings.TrimSpace(ed.ProjectName)
							if proj == "" {
								proj = "待输入单号自动识别"
							}
							v.Text(proj).FontSize(13).Color(theme.Text).Ellipsis().Basis(0).Grow(1)
						})

						// 日期 / 小时 / 活动 紧凑排布
						v.Row().FillWidth().Items(v.Start).Gap(10).Children(func() {
							v.Column().Width(148).Shrink(0).Gap(4).Children(func() {
								v.Text("日期").FontSize(12).Color(theme.InkMuted)
								m.datePicker("time-edit-modal", "编辑工时日期", &ed.SpentOn, "选择日期", false, busy)
							})
							v.Column().Width(110).Shrink(0).Gap(4).Children(func() {
								v.Text("小时").FontSize(12).Color(theme.InkMuted)
								v.Key("time-edit-hours")
								v.TextField(&ed.Hours, "编辑工时耗时", "1.5 或 1:30").FillWidth().Disabled(busy)
								if strings.TrimSpace(ed.Hours) != "" {
									if hrs, err := workbench.ParseHours(ed.Hours); err == nil {
										v.Text(fmt.Sprintf("= %.2g h", hrs)).FontSize(11).Bold().Color(theme.Success)
									} else {
										v.Text(err.Error()).FontSize(11).Color(theme.Warn)
									}
								}
							})
							v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
								v.Text("活动").FontSize(12).Color(theme.InkMuted)
								selectRef("编辑工时活动", &ed.ActivityID, m.Catalog.Activities, false, "选择活动", len(m.Catalog.Activities) == 0 || busy)
							})
						})

						// 注释
						v.Column().FillWidth().Gap(4).Children(func() {
							v.Text("注释").FontSize(12).Color(theme.InkMuted)
							v.Key("time-edit-comments")
							tf := v.TextField(&ed.Comments, "编辑工时备注", "填写工作内容说明").FillWidth().Disabled(busy)
							if tf.Submitted() {
								m.SubmitTimeEntryEdit()
							}
						})

						if ed.Err != "" {
							v.Wrap(ed.Err).FillWidth().FontSize(12).Color(theme.Warn)
						}
					})

					// 底部操作栏（支持内联二次确认删除，无弹窗叠弹窗）
					if ed.ConfirmDelete {
						v.Row().FillWidth().Background(theme.WarnBg).Radius(8).PadX(12).PadY(9).Items(v.Center).Gap(8).Children(func() {
							v.Text("确认删除这条工时记录？").FontSize(13).Bold().Color(theme.Warn).Basis(0).Grow(1)
							if components.Hand(components.LabelButton("取消", "取消删除工时").Outline().Height(28).PadX(10).Disabled(busy)).Clicked() {
								ed.ConfirmDelete = false
							}
							delTxt := "确认删除"
							if ed.Deleting {
								delTxt = "删除中…"
							}
							if components.Hand(components.LabelButton(delTxt, "确认删除工时").Danger().Height(28).PadX(12).Disabled(busy)).Clicked() {
								m.DeleteTimeEntry()
							}
						})
					} else {
						v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
							if components.Hand(components.LabelButton("删除", "删除工时").Danger().Outline().Height(30).PadX(12).Disabled(busy)).Clicked() {
								ed.ConfirmDelete = true
								ed.Err = ""
							}
							v.Spacer()
							if components.Hand(components.LabelButton("取消", "取消编辑工时").Outline().Height(30).PadX(14).Disabled(busy)).Clicked() {
								m.CloseTimeEntryEdit()
								return
							}
							saveTxt := "保存"
							if ed.Submitting {
								saveTxt = "保存中…"
							}
							if components.Hand(components.LabelButton(saveTxt, "保存工时").Primary().Height(30).PadX(16).Disabled(busy)).Clicked() {
								m.SubmitTimeEntryEdit()
							}
						})
					}
				})
			})
		})
	})
}
