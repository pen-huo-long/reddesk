package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
	"reddesk/internal/store"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

var (
	detailMRIcon = gfx.Icon{ViewBox: 24, Stroke: 2.0, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(6, 5), gfx.LineTo(6, 19),
		gfx.MoveTo(18, 17), gfx.LineTo(18, 10), gfx.LineTo(14, 6), gfx.LineTo(11, 6),
		gfx.MoveTo(13, 4), gfx.LineTo(11, 6), gfx.LineTo(13, 8),
	}}
	glCopyIcon = gfx.Icon{ViewBox: 24, Stroke: 2.0, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(9, 9), gfx.LineTo(19, 9), gfx.LineTo(19, 19), gfx.LineTo(9, 19), gfx.ClosePath(),
		gfx.MoveTo(5, 15), gfx.LineTo(5, 5), gfx.LineTo(15, 5),
	}}
	glCheckIcon = gfx.Icon{ViewBox: 24, Stroke: 2.4, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(5, 13), gfx.LineTo(10, 18), gfx.LineTo(19, 7),
	}}
	glPipeSuccessIcon  = newGitLabPipeIcon(circleCommands(12, 12, 9), gfx.MoveTo(8, 12.2), gfx.LineTo(10.8, 15.2), gfx.LineTo(16.4, 9.2))
	glPipeFailedIcon   = newGitLabPipeIcon(circleCommands(12, 12, 9), gfx.MoveTo(8.8, 8.8), gfx.LineTo(15.2, 15.2), gfx.MoveTo(15.2, 8.8), gfx.LineTo(8.8, 15.2))
	glPipeRunningIcon  = newGitLabRunningIcon()
	glPipePendingIcon  = newGitLabPipeIcon(circleCommands(12, 12, 9), gfx.MoveTo(9.6, 8.4), gfx.LineTo(9.6, 15.6), gfx.MoveTo(14.4, 8.4), gfx.LineTo(14.4, 15.6))
	glPipeCanceledIcon = newGitLabPipeIcon(circleCommands(12, 12, 9), gfx.MoveTo(8.6, 15.4), gfx.LineTo(15.4, 8.6))
	glPipeSkippedIcon  = newGitLabPipeIcon(circleCommands(12, 12, 9), gfx.MoveTo(7.8, 12), gfx.LineTo(15.2, 12), gfx.MoveTo(12.6, 9.2), gfx.LineTo(15.4, 12), gfx.LineTo(12.6, 14.8))
	glPipeManualIcon   = newGitLabPipeIcon(circleCommands(12, 12, 9), gfx.MoveTo(10, 8.8), gfx.LineTo(15.8, 12), gfx.LineTo(10, 15.2), gfx.ClosePath())
)

func circleCommands(cx, cy, r float32) []gfx.PathCommand {
	k := float32(0.55228475) * r
	return []gfx.PathCommand{
		gfx.MoveTo(cx+r, cy),
		gfx.CubicTo(cx+r, cy+k, cx+k, cy+r, cx, cy+r),
		gfx.CubicTo(cx-k, cy+r, cx-r, cy+k, cx-r, cy),
		gfx.CubicTo(cx-r, cy-k, cx-k, cy-r, cx, cy-r),
		gfx.CubicTo(cx+k, cy-r, cx+r, cy-k, cx+r, cy),
		gfx.ClosePath(),
	}
}

func newGitLabPipeIcon(circle []gfx.PathCommand, inner ...gfx.PathCommand) gfx.Icon {
	cmds := make([]gfx.PathCommand, 0, len(circle)+len(inner))
	cmds = append(cmds, circle...)
	cmds = append(cmds, inner...)
	return gfx.Icon{ViewBox: 24, Stroke: 2.0, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: cmds}
}

func newGitLabRunningIcon() gfx.Icon {
	const r float32 = 9
	const k float32 = 0.55228475 * r
	const ir float32 = 4.6
	const ik float32 = 0.55228475 * ir
	return gfx.Icon{
		ViewBox: 24,
		Stroke:  2.0,
		Cap:     gfx.CapRound,
		Join:    gfx.JoinRound,
		Commands: []gfx.PathCommand{
			// 外圈 3/4 圆弧（顶部右侧留缺口，模拟 GitLab 运行中环形进度）
			gfx.MoveTo(12+r, 12),
			gfx.CubicTo(12+r, 12+k, 12+k, 12+r, 12, 12+r),
			gfx.CubicTo(12-k, 12+r, 12-r, 12+k, 12-r, 12),
			gfx.CubicTo(12-r, 12-k, 12-k, 12-r, 12, 12-r),
			// 内圈半弧
			gfx.MoveTo(12, 12-ir),
			gfx.CubicTo(12+ik, 12-ir, 12+ir, 12-ik, 12+ir, 12),
			gfx.CubicTo(12+ir, 12+ik, 12+ik, 12+ir, 12, 12+ir),
		},
	}
}

func pipelineStatusVisual(status string) (gfx.Icon, gfx.Color, string) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "success":
		if theme.Dark {
			return glPipeSuccessIcon, gfx.RGB(82, 184, 122), "通过"
		}
		return glPipeSuccessIcon, gfx.RGB(16, 133, 72), "通过"
	case "failed":
		if theme.Dark {
			return glPipeFailedIcon, gfx.RGB(245, 127, 108), "失败"
		}
		return glPipeFailedIcon, gfx.RGB(221, 43, 14), "失败"
	case "running":
		if theme.Dark {
			return glPipeRunningIcon, gfx.RGB(99, 166, 233), "运行中"
		}
		return glPipeRunningIcon, gfx.RGB(31, 117, 203), "运行中"
	case "pending", "waiting_for_resource", "preparing":
		if theme.Dark {
			return glPipePendingIcon, gfx.RGB(233, 190, 116), "等待中"
		}
		return glPipePendingIcon, gfx.RGB(193, 125, 16), "等待中"
	case "canceled":
		if theme.Dark {
			return glPipeCanceledIcon, gfx.RGB(164, 163, 168), "已取消"
		}
		return glPipeCanceledIcon, gfx.RGB(98, 97, 104), "已取消"
	case "skipped":
		if theme.Dark {
			return glPipeSkippedIcon, gfx.RGB(164, 163, 168), "已跳过"
		}
		return glPipeSkippedIcon, gfx.RGB(115, 114, 120), "已跳过"
	case "manual":
		if theme.Dark {
			return glPipeManualIcon, gfx.RGB(164, 163, 168), "手动"
		}
		return glPipeManualIcon, gfx.RGB(98, 97, 104), "手动"
	default:
		if theme.Dark {
			return glPipeManualIcon, gfx.RGB(164, 163, 168), status
		}
		return glPipeManualIcon, gfx.RGB(98, 97, 104), status
	}
}

func mrStateColors(state string) (bg, fg gfx.Color) {
	if theme.Dark {
		switch state {
		case "opened", "running", "pending":
			return gfx.RGB(20, 62, 40), gfx.RGB(134, 239, 172)
		case "merged", "success":
			return gfx.RGB(24, 52, 92), gfx.RGB(147, 197, 253)
		case "closed", "failed", "canceled":
			return gfx.RGB(78, 28, 28), gfx.RGB(252, 165, 165)
		default:
			return gfx.RGB(51, 65, 85), gfx.RGB(203, 213, 225)
		}
	}
	switch state {
	case "opened", "running", "pending":
		return gfx.RGB(195, 230, 205), gfx.RGB(36, 102, 59)
	case "merged", "success":
		return gfx.RGB(203, 226, 249), gfx.RGB(11, 92, 173)
	case "closed", "failed", "canceled":
		return gfx.RGB(253, 212, 205), gfx.RGB(174, 24, 0)
	default:
		return gfx.RGB(226, 227, 229), gfx.RGB(65, 70, 75)
	}
}

func renderMRBadge(text, state string) {
	bg, fg := mrStateColors(state)
	v.Row().Background(bg).Radius(9).PadX(7).PadY(1).Shrink(0).Items(v.Center).Justify(v.Center).Unselectable().Children(func() {
		v.Text(text).FontSize(11).Bold().Color(fg)
	})
}

func renderMetaTip(key, text, tip string, color gfx.Color, bold bool) {
	v.Key(key)
	id := v.ID()
	box := v.Row().Shrink(0).Items(v.Center).PadX(4).PadY(1).Radius(4).Unselectable()
	box = box.HitWith(id, key, gfx.HitOptions{
		Role:      gfx.RoleGroup,
		Cursor:    gfx.PointerCursorDefault,
		SkipFocus: true,
		SkipTab:   true,
	})
	if tip != "" {
		box = box.Tooltip(tip)
	}
	box.Children(func() {
		t := v.Text(text).FontSize(11).Color(color)
		if bold {
			t = t.Bold()
		}
	})
}

func (m *model) renderMRPipelineBadge(key string, mr gitlab.MergeRequest) {
	if mr.HeadPipeline == nil || strings.TrimSpace(mr.HeadPipeline.Status) == "" {
		return
	}
	p := mr.HeadPipeline
	icon, fg, zhLabel := pipelineStatusVisual(p.Status)
	tip := fmt.Sprintf("最新流水线 #%d · %s (%s)", p.ID, zhLabel, p.Status)
	if p.WebURL != "" {
		tip += " — 点击在浏览器查看"
	}
	btn := components.IconButton(components.IconButtonSpec{
		Label:     key,
		Icon:      icon,
		Size:      22,
		IconSize:  16,
		Radius:    11,
		Bg:        components.TransparentSlot,
		HoverBg:   theme.Blue,
		PressBg:   theme.BlueHover,
		Ink:       fg,
		HoverInk:  fg,
		Tooltip:   tip,
		SkipFocus: true,
	})
	if btn.Clicked() && p.WebURL != "" {
		m.openExternal(p.WebURL)
	}
}

func (m *model) copyBranchWithFeedback(branch, label string) {
	copied := m.copiedBranch == branch && time.Now().Before(m.copiedUntil)
	icon := glCopyIcon
	ink := theme.InkMuted
	tip := "复制分支名：" + branch
	if copied {
		icon = glCheckIcon
		ink = theme.Success
		tip = "已复制"
	}
	btn := components.IconButton(components.IconButtonSpec{
		Label:     label,
		Icon:      icon,
		Size:      22,
		IconSize:  12,
		Radius:    4,
		Bg:        gfx.Color{},
		HoverBg:   theme.Hover,
		PressBg:   theme.Press,
		Ink:       ink,
		Tooltip:   tip,
		SkipFocus: true,
	})
	if btn.Clicked() {
		if v.SetClipboardText(branch) == nil {
			m.copiedBranch = branch
			m.copiedUntil = time.Now().Add(2 * time.Second)
			if c := v.Canvas(); c != nil {
				c.RequestFrameIn(2100 * time.Millisecond)
			}
		} else {
			m.Message = "无法访问剪贴板"
		}
	}
}

func branchLinkTooltip(br string, mr gitlab.MergeRequest) string {
	if strings.TrimSpace(mr.Title) != "" {
		return fmt.Sprintf("%s\n%s — 点击在浏览器打开 MR", mr.Title, br)
	}
	return "点击在浏览器打开 MR：" + br
}

type branchMRWidgetLabels struct {
	linkLabel string
	copyLabel string
	pipeLabel string
	tsKey     string
}

func (m *model) renderBranchMRInline(br string, mr gitlab.MergeRequest, labels branchMRWidgetLabels) v.Box {
	renderMRBadge(gitlab.MRStateText(mr.State), mr.State)
	linkBtn := components.Hand(
		v.ButtonBase(labels.linkLabel).Height(24).PadX(7).Radius(5).
			Background(theme.White).Border(1, theme.Border).Tooltip(branchLinkTooltip(br, mr)),
	).Hover(v.Look{}.Background(theme.Blue).Border(theme.Accent)).
		Pressed(v.Look{}.Background(theme.BlueHover).Border(theme.Accent)).
		Children(func() {
			v.Text(br).FontSize(13).Bold().Color(theme.Accent).Ellipsis()
		})
	if linkBtn.Clicked() && mr.WebURL != "" {
		m.openExternal(mr.WebURL)
	}
	m.copyBranchWithFeedback(br, labels.copyLabel)
	m.renderMRPipelineBadge(labels.pipeLabel, mr)
	ts, tsTip := mr.UpdatedAt, "更新时间"
	if mr.MergedAt != "" {
		ts, tsTip = mr.MergedAt, "合并时间"
	}
	if ts != "" {
		renderMetaTip(labels.tsKey, "("+gitlab.FormatDateTime(ts)+")", tsTip, theme.InkMuted, false)
	}
	return linkBtn
}

func (m *model) renderBranchFieldValue(tab *workbench.Tab, raw any) {
	s := strings.TrimSpace(value(raw))
	if s == "" || s == "—" {
		v.Wrap(s)
		return
	}
	branches := gitlab.ExtractBranchesFromField(s, m.GitLabConfig.NormalizedPrefixes())
	if len(branches) == 0 {
		v.Wrap(s)
		return
	}
	v.Column().FillWidth().Gap(4).Children(func() {
		for idx, br := range branches {
			v.Key(fmt.Sprintf("br-field-%d-%d", tab.Issue.ID, idx))
			mr, hasMR := tab.GitLabPrimaryMR[br]
			v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
				if hasMR {
					m.renderBranchMRInline(br, mr, branchMRWidgetLabels{
						linkLabel: "打开分支 MR " + br,
						copyLabel: "复制分支 " + br,
						pipeLabel: fmt.Sprintf("打开分支流水线 %d-%d", tab.Issue.ID, mr.ID),
						tsKey:     fmt.Sprintf("br-field-ts-%d-%d", tab.Issue.ID, idx),
					})
				} else {
					renderMetaTip(fmt.Sprintf("br-field-plain-%d-%d", tab.Issue.ID, idx), br, "未找到关联 MR，点击右侧图标可复制分支名", theme.Text, false)
					m.copyBranchWithFeedback(br, "复制分支 "+br)
				}
			})
		}
	})
}

func (m *model) gitlabMRsSection(state *tabViewState, tab *workbench.Tab) {
	if tab == nil || tab.Issue.ID <= 0 {
		return
	}
	if state.gitlabRelInitID != tab.Issue.ID {
		state.gitlabRelInitID = tab.Issue.ID
		state.mrsOpen = true
		state.testsOpen = true
	}
	if !tab.GitLabLoading && tab.GitLabErr == "" && len(tab.GitLabAllMRs) == 0 {
		return
	}
	v.Divider()
	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(6).Children(func() {
		components.Row(func() {
			arrow := "▸"
			if state.mrsOpen {
				arrow = "▾"
			}
			title := fmt.Sprintf("%s 相关的 MRs (%d)", arrow, len(tab.GitLabAllMRs))
			if components.Hand(components.LabelButton(title, "切换相关的 MRs").Ghost().Height(28).PadX(4)).Clicked() {
				state.mrsOpen = !state.mrsOpen
			}
			if len(tab.GitLabAllMRs) > 0 {
				counts := map[string]int{}
				for _, mr := range tab.GitLabAllMRs {
					counts[mr.State]++
				}
				for _, st := range []string{"opened", "merged", "closed", "locked"} {
					if counts[st] > 0 {
						renderMRBadge(fmt.Sprintf("%s %d", gitlab.MRStateText(st), counts[st]), st)
					}
				}
			}
			v.Spacer()
			if tab.GitLabLoading {
				components.Small("正在同步 GitLab…")
			}
			if detailIconAction(detailRefreshIcon, "刷新 GitLab 关联", tab.GitLabLoading).Clicked() {
				m.LoadTabGitLab(tab)
			}
		})
		if !state.mrsOpen {
			return
		}
		if tab.GitLabErr != "" && len(tab.GitLabAllMRs) == 0 {
			v.Text(tab.GitLabErr).FontSize(12).Color(theme.Warn)
			return
		}
		for idx, mr := range tab.GitLabAllMRs {
			v.Key(fmt.Sprintf("gl-mr-row-%d-%d", mr.ID, idx))
			mrCopy := mr
			base := v.Row().FillWidth().Background(theme.White).Radius(6).PadX(10).PadY(6).Items(v.Center).Gap(8)
			base.Children(func() {
				renderMRBadge(gitlab.MRStateText(mrCopy.State), mrCopy.State)
				if pp := mrCopy.ProjectPath(); pp != "" {
					v.Text(pp).FontSize(11).Muted().Shrink(0)
				}
				titleText := mrCopy.SourceBranch
				if mrCopy.Title != "" {
					titleText += " — " + mrCopy.Title
				}
				openBtn := components.Hoverable(
					v.ButtonBase("打开 MR "+mrCopy.SourceBranch).Basis(0).Grow(1).Radius(4).PadX(4).PadY(2).Tooltip(branchLinkTooltip(mrCopy.SourceBranch, mrCopy)),
					theme.Blue, theme.BlueHover,
				).Children(func() {
					v.Row().FillWidth().Items(v.Center).Gap(4).Children(func() {
						if mrCopy.Draft {
							renderMRBadge("Draft", "locked")
						}
						v.Text(titleText).FontSize(13).Color(theme.Accent).Ellipsis().Basis(0).Grow(1)
					})
				})
				if openBtn.Clicked() && mrCopy.WebURL != "" {
					m.openExternal(mrCopy.WebURL)
				}
				m.copyBranchWithFeedback(mrCopy.SourceBranch, fmt.Sprintf("复制关联分支 %d", mrCopy.ID))
				m.renderMRPipelineBadge(fmt.Sprintf("打开 MR 流水线 %d", mrCopy.ID), mrCopy)
				if mrCopy.Author.Name != "" {
					renderMetaTip(fmt.Sprintf("mr-author-%d", mrCopy.ID), mrCopy.Author.Name, "作者", theme.InkMuted, false)
				}
				assignee := mrCopy.AssigneeNames()
				if assignee == "" {
					assignee = "未指派"
				}
				renderMetaTip(fmt.Sprintf("mr-assignee-%d", mrCopy.ID), assignee, "指派", theme.InkMuted, false)
				reviewer := mrCopy.ReviewerNames()
				if reviewer == "" {
					reviewer = "无审阅者"
				}
				renderMetaTip(fmt.Sprintf("mr-reviewer-%d", mrCopy.ID), reviewer, "审阅者", theme.InkMuted, false)
				if mrCopy.UserNotesCount > 0 {
					renderMetaTip(fmt.Sprintf("mr-notes-%d", mrCopy.ID), fmt.Sprintf("%d", mrCopy.UserNotesCount), fmt.Sprintf("%d 条评论", mrCopy.UserNotesCount), theme.InkMuted, false)
				} else {
					renderMetaTip(fmt.Sprintf("mr-notes-%d", mrCopy.ID), "-", "暂无评论", theme.InkMuted, false)
				}
				if mrCopy.BlockingDiscussionsResolved {
					renderMetaTip(fmt.Sprintf("mr-disc-%d", mrCopy.ID), "✓", "所有评论已解决", theme.Success, true)
				} else {
					renderMetaTip(fmt.Sprintf("mr-disc-%d", mrCopy.ID), "!", "有待解决的评论", theme.WarnPanelBorder, true)
				}
				ts, tsTip := mrCopy.UpdatedAt, "更新时间"
				if ts == "" && mrCopy.MergedAt != "" {
					ts, tsTip = mrCopy.MergedAt, "合并时间"
				}
				if ts != "" {
					renderMetaTip(fmt.Sprintf("mr-time-%d", mrCopy.ID), gitlab.FormatDateTime(ts), tsTip, theme.InkMuted, false)
				}
			})
		}
	})
}

func (m *model) dashboardMyMRScopeTabs(w store.Widget, ws *workbench.WidgetData) {
	all, authored, assigned, reviewer := ws.MRCounts()
	type scopeOpt struct {
		key   string
		label string
		count int
	}
	opts := []scopeOpt{
		{"", "与我相关", all},
		{"authored", "我创建的", authored},
		{"assigned", "指派给我", assigned},
		{"reviewer", "待我审阅", reviewer},
	}
	for _, opt := range opts {
		selected := w.MRScope == opt.key
		bg, fg, hoverBg, border := theme.White, theme.InkMuted, theme.Hover, theme.Border
		if selected {
			bg, fg, hoverBg, border = theme.Blue, theme.Accent, theme.BlueHover, theme.Accent
		}
		text := fmt.Sprintf("%s %d", opt.label, opt.count)
		btn := components.Hoverable(
			v.ButtonBase("筛选 MR "+opt.label).Height(24).PadX(8).Radius(12).Shrink(0).
				Background(bg).Border(1, border),
			hoverBg, theme.Press,
		).Children(func() {
			t := v.Text(text).FontSize(11).Color(fg)
			if selected {
				t.Bold()
			}
		})
		if btn.Clicked() && !selected {
			m.UpdateWidgetMRScope(w.ID, opt.key)
		}
	}
}

func (m *model) dashboardMyMRsBody(w store.Widget, ws *workbench.WidgetData) {
	if !m.GitLabConfigured() {
		v.Column().Basis(0).Grow(1).FillWidth().Items(v.Center).Justify(v.Center).Gap(10).Children(func() {
			components.Small("尚未配置 GitLab 实例地址或访问令牌")
			if components.Hand(v.Button("前往 GitLab 设置").Outline()).Clicked() {
				m.updates.modalOpen = false
				m.updates.settingsOpen = true
				m.updates.settingsTab = "gitlab"
				m.glEditLoaded = false
			}
		})
		return
	}
	if ws.Err != "" {
		v.Wrap(ws.Err).FillWidth().Color(theme.Warn)
		return
	}
	mrs := ws.FilteredMRs(w.MRScope)
	if len(mrs) == 0 {
		if len(ws.MRs) > 0 {
			components.Small("当前分类下暂无待处理的 MR")
		} else {
			components.Small("暂无待处理的 MR")
		}
		return
	}
	if m.widgetLists == nil {
		m.widgetLists = make(map[string]*v.ListState)
	}
	if m.widgetListVers == nil {
		m.widgetListVers = make(map[string]uint64)
	}
	listState := m.widgetLists[w.ID]
	if listState == nil || m.widgetListVers[w.ID] != ws.ListVersion {
		listState = &v.ListState{NoTypeahead: true}
		m.widgetLists[w.ID] = listState
		m.widgetListVers[w.ID] = ws.ListVersion
	} else {
		listState.NoTypeahead = true
	}
	v.Key("widget-mr-list/" + w.ID)
	v.List(listState, len(mrs), func(lr v.ListRow) {
		lr.Element.FillWidth().PadBottom(8)
		m.dashboardMRRow(mrs[lr.Index])
	}).Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12)
}

func (m *model) dashboardMRRow(mr gitlab.MergeRequest) {
	now := time.Now()
	mrCopy := mr
	v.Column().FillWidth().Background(theme.White).Border(1, theme.Border).Radius(7).PadX(10).PadY(7).Gap(4).Children(func() {
		// 第一行：流水线状态图标 + Draft 标签 + 完整连贯标题（点击打开浏览器）+ 最右侧轻量 #ID 跳转胶囊
		v.Row().FillWidth().Items(v.Center).Gap(5).Children(func() {
			m.renderMRPipelineBadge(fmt.Sprintf("工作台 MR 流水线 %d", mrCopy.ID), mrCopy)
			if mrCopy.Draft {
				renderMRBadge("Draft", "locked")
			}
			fullTitle := strings.TrimSpace(mrCopy.Title)
			if fullTitle == "" {
				fullTitle = mrCopy.SourceBranch
			}
			mrTip := fullTitle
			if mrTip != "" {
				mrTip += "\n点击在浏览器打开 MR"
			} else {
				mrTip = "点击在浏览器打开 MR"
			}
			titleBtn := components.Hoverable(
				v.ButtonBase(fmt.Sprintf("打开工作台 MR %d", mrCopy.ID)).
					Basis(0).Grow(1).Height(22).PadX(4).Radius(4).Tooltip(mrTip),
				theme.Blue, theme.BlueHover,
			).Children(func() {
				v.Text(fullTitle).FontSize(13).Bold().Color(theme.Text).Ellipsis().Basis(0).Grow(1)
			})
			if titleBtn.Clicked() && mrCopy.WebURL != "" {
				m.openExternal(mrCopy.WebURL)
			}
			// 从标题提取去重后的工单 ID（最多展示前 2 个）作为最右侧轻量跳转标签
			seen := make(map[int]bool, 2)
			var issueIDs []int
			for _, seg := range gitlab.SplitTitleIssueRefs(mrCopy.Title) {
				if seg.IssueID <= 0 || seen[seg.IssueID] {
					continue
				}
				seen[seg.IssueID] = true
				issueIDs = append(issueIDs, seg.IssueID)
				if len(issueIDs) >= 2 {
					break
				}
			}
			for _, issueID := range issueIDs {
				tip := fmt.Sprintf("打开工单 #%d", issueID)
				if ref, ok := m.IssueRefs[issueID]; ok && strings.TrimSpace(ref.Subject) != "" {
					if ref.Status != "" {
						tip = fmt.Sprintf("#%d [%s] %s\n点击打开工单", issueID, ref.Status, ref.Subject)
					} else {
						tip = fmt.Sprintf("#%d %s\n点击打开工单", issueID, ref.Subject)
					}
				}
				id := issueID
				btn := components.Hand(
					v.ButtonBase(fmt.Sprintf("跳转工单 #%d (MR %d)", id, mrCopy.ID)).
						Height(20).PadX(6).Radius(10).Shrink(0).
						Background(theme.Faint).Border(1, theme.Border).Tooltip(tip),
				).Hover(v.Look{}.Background(theme.Blue).Border(theme.Accent)).
					Pressed(v.Look{}.Background(theme.BlueHover).Border(theme.Accent)).
					Children(func() {
						v.Text(fmt.Sprintf("#%d", id)).FontSize(11).Color(theme.Accent)
					})
				if btn.Clicked() {
					m.navigateToRow(r.Row{ID: id}, true)
				}
			}
		})

		// 第二行：项目!IID + 分支名 + 复制 + 关键元信息（均采用悬停提示，无文本光标覆盖）
		v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
			refText := strings.TrimSpace(mrCopy.References.Full)
			if refText == "" && mrCopy.IID > 0 {
				refText = fmt.Sprintf("!%d", mrCopy.IID)
			}
			if refText != "" {
				renderMetaTip(fmt.Sprintf("dash-mr-ref-%d", mrCopy.ID), refText, "所属项目", theme.InkMuted, false)
			}
			v.Text(mrCopy.SourceBranch).FontSize(11).Muted().Ellipsis().Basis(0).Grow(1)
			m.copyBranchWithFeedback(mrCopy.SourceBranch, fmt.Sprintf("复制工作台分支 %d", mrCopy.ID))
			if mrCopy.Author.Name != "" {
				renderMetaTip(fmt.Sprintf("dash-mr-author-%d", mrCopy.ID), mrCopy.Author.Name, "作者", theme.InkMuted, false)
			}
			assignee := mrCopy.AssigneeNames()
			if assignee == "" {
				assignee = "未指派"
			}
			renderMetaTip(fmt.Sprintf("dash-mr-assignee-%d", mrCopy.ID), assignee, "指派", theme.InkMuted, false)
			if reviewer := mrCopy.ReviewerNames(); reviewer != "" {
				renderMetaTip(fmt.Sprintf("dash-mr-reviewer-%d", mrCopy.ID), reviewer, "审阅者", theme.InkMuted, false)
			}
			if mrCopy.UserNotesCount > 0 {
				renderMetaTip(fmt.Sprintf("dash-mr-notes-%d", mrCopy.ID), fmt.Sprintf("%d", mrCopy.UserNotesCount), fmt.Sprintf("%d 条评论", mrCopy.UserNotesCount), theme.InkMuted, false)
			} else {
				renderMetaTip(fmt.Sprintf("dash-mr-notes-%d", mrCopy.ID), "-", "暂无评论", theme.InkMuted, false)
			}
			if mrCopy.BlockingDiscussionsResolved {
				renderMetaTip(fmt.Sprintf("dash-mr-disc-%d", mrCopy.ID), "✓", "所有评论已解决", theme.Success, true)
			} else {
				renderMetaTip(fmt.Sprintf("dash-mr-disc-%d", mrCopy.ID), "!", "有待解决的评论", theme.WarnPanelBorder, true)
			}
			if mrCopy.UpdatedAt != "" {
				renderMetaTip(fmt.Sprintf("dash-mr-time-%d", mrCopy.ID), gitlab.FormatRelativeTime(mrCopy.UpdatedAt, now), "更新时间 "+gitlab.FormatDateTime(mrCopy.UpdatedAt), theme.InkMuted, false)
			}
		})
	})
}

func (m *model) gitlabTestsSection(state *tabViewState, tab *workbench.Tab) {
	if tab == nil || tab.Issue.ID <= 0 || len(tab.GitLabTests) == 0 {
		return
	}
	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(6).Children(func() {
		components.Row(func() {
			arrow := "▸"
			if state.testsOpen {
				arrow = "▾"
			}
			if components.Hand(components.LabelButton(fmt.Sprintf("%s 相关的测试 (%d)", arrow, len(tab.GitLabTests)), "切换相关的测试").Ghost().Height(28).PadX(4)).Clicked() {
				state.testsOpen = !state.testsOpen
			}
			counts := map[string]int{}
			for _, t := range tab.GitLabTests {
				counts[t.Status]++
			}
			for _, st := range []string{"running", "success", "failed", "pending"} {
				if counts[st] > 0 {
					renderMRBadge(fmt.Sprintf("%s %d", strings.ToUpper(st[:1])+st[1:], counts[st]), st)
				}
			}
			v.Spacer()
		})
		if !state.testsOpen {
			return
		}
		prefix := strings.TrimSpace(m.GitLabConfig.CustomTestPipelinePrefix)
		for idx, job := range tab.GitLabTests {
			v.Key(fmt.Sprintf("gl-test-%d-%d", job.ID, idx))
			j := job
			v.Row().FillWidth().Background(theme.White).Radius(6).PadX(10).PadY(6).Items(v.Center).Gap(8).Children(func() {
				statusLabel := j.Status
				if len(statusLabel) > 0 {
					statusLabel = strings.ToUpper(statusLabel[:1]) + statusLabel[1:]
				}
				renderMRBadge(statusLabel, j.Status)
				resText := "资源组：" + j.FormatResources()
				targetURL := ""
				if prefix != "" && j.GitLabPipelineID > 0 {
					targetURL = fmt.Sprintf("%s%d", prefix, j.GitLabPipelineID)
				}
				if targetURL != "" {
					btn := components.Hoverable(
						v.ButtonBase(fmt.Sprintf("打开测试流水线 %d", j.GitLabPipelineID)).Basis(0).Grow(1).Radius(4).PadX(4).PadY(2),
						theme.Hover, theme.Press,
					).Children(func() {
						v.Text(resText).FontSize(13).Color(theme.Accent).Ellipsis()
					})
					if btn.Clicked() {
						m.openExternal(targetURL)
					}
				} else {
					v.Text(resText).FontSize(13).Ellipsis().Basis(0).Grow(1)
				}
				renderMetaTip(fmt.Sprintf("gl-test-extra-%d", j.ID), j.FormatExtraInfo(), "其他信息", theme.InkMuted, false)
				if u := j.UserDisplay(); u != "" {
					renderMetaTip(fmt.Sprintf("gl-test-user-%d", j.ID), u, "用户", theme.InkMuted, false)
				}
				if j.CreationTime != "" {
					renderMetaTip(fmt.Sprintf("gl-test-ts-%d", j.ID), gitlab.FormatDateTime(j.CreationTime), "创建时间", theme.InkMuted, false)
				}
			})
		}
	})
}
