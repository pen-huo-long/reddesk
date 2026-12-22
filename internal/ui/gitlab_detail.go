package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/gitlab"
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
)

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
	v.Row().Background(bg).Radius(9).PadX(7).PadY(1).Shrink(0).Items(v.Center).Justify(v.Center).Children(func() {
		v.Text(text).FontSize(11).Bold().Color(fg)
	})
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
					renderMRBadge(gitlab.MRStateText(mr.State), mr.State)
					linkBtn := components.Hand(components.LabelButton(br, "打开分支 MR "+br).Ghost().Height(24).PadX(4))
					if linkBtn.Clicked() && mr.WebURL != "" {
						m.openExternal(mr.WebURL)
					}
					m.copyBranchWithFeedback(br, "复制分支 "+br)
					ts := mr.MergedAt
					if ts == "" {
						ts = mr.UpdatedAt
					}
					if ts != "" {
						v.Text("(" + gitlab.FormatDateTime(ts) + ")").FontSize(11).Muted().Shrink(0)
					}
				} else {
					v.Text(br).FontSize(13).Ellipsis()
					m.copyBranchWithFeedback(br, "复制分支 "+br)
				}
			})
		}
	})
}

func (m *model) renderBranchChipStrip(keyPrefix, text string, tab *workbench.Tab) {
	if tab == nil || len(tab.GitLabPrimaryMR) == 0 || strings.TrimSpace(text) == "" {
		return
	}
	branches := gitlab.ExtractBranches(text, m.GitLabConfig.NormalizedPrefixes())
	var matched []string
	for _, br := range branches {
		if _, ok := tab.GitLabPrimaryMR[br]; ok {
			matched = append(matched, br)
		}
	}
	if len(matched) == 0 {
		return
	}
	v.Row().FillWidth().Items(v.Center).Gap(8).PadTop(2).Children(func() {
		for idx, br := range matched {
			mr := tab.GitLabPrimaryMR[br]
			v.Key(fmt.Sprintf("%s-br-%d", keyPrefix, idx))
			v.Row().Background(theme.Faint).Border(1, theme.Border).Radius(6).PadX(6).PadY(2).Items(v.Center).Gap(5).Children(func() {
				renderMRBadge(gitlab.MRStateText(mr.State), mr.State)
				btn := components.Hand(components.LabelButton(br, "打开 MR "+br).Ghost().Height(20).PadX(2))
				if btn.Clicked() && mr.WebURL != "" {
					m.openExternal(mr.WebURL)
				}
				m.copyBranchWithFeedback(br, fmt.Sprintf("复制 %s-%s", keyPrefix, br))
				ts := mr.MergedAt
				if ts == "" {
					ts = mr.UpdatedAt
				}
				if ts != "" {
					v.Text(gitlab.FormatDateTime(ts)).FontSize(10).Muted().Shrink(0)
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
					v.ButtonBase("打开 MR "+mrCopy.SourceBranch).Basis(0).Grow(1).Radius(4).PadX(4).PadY(2).Tooltip(mrCopy.Title),
					theme.Hover, theme.Press,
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
				if mrCopy.Author.Name != "" {
					v.Text(mrCopy.Author.Name).FontSize(11).Muted().Shrink(0)
				}
				assignee := mrCopy.AssigneeNames()
				if assignee == "" {
					assignee = "未指派"
				}
				v.Text("指派:" + assignee).FontSize(11).Muted().Shrink(0)
				reviewer := mrCopy.ReviewerNames()
				if reviewer == "" {
					reviewer = "无审阅者"
				}
				v.Text("审:" + reviewer).FontSize(11).Muted().Shrink(0)
				if mrCopy.UserNotesCount > 0 {
					v.Text(fmt.Sprintf("%d评", mrCopy.UserNotesCount)).FontSize(11).Muted().Shrink(0)
				} else {
					v.Text("-").FontSize(11).Muted().Shrink(0)
				}
				if mrCopy.BlockingDiscussionsResolved {
					v.Text("✓").FontSize(12).Bold().Color(theme.Success).Shrink(0)
				} else {
					v.Text("!").FontSize(12).Bold().Color(theme.WarnPanelBorder).Shrink(0)
				}
				ts := mrCopy.UpdatedAt
				if ts == "" {
					ts = mrCopy.MergedAt
				}
				if ts != "" {
					v.Text(gitlab.FormatDateTime(ts)).FontSize(11).Muted().Shrink(0)
				}
			})
		}
	})
}

func (m *model) gitlabTestsSection(state *tabViewState, tab *workbench.Tab) {
	if tab == nil || tab.Issue.ID <= 0 {
		return
	}
	hasTests := len(tab.GitLabTests) > 0
	hasPipes := len(tab.GitLabPipelines) > 0
	if !hasTests && !hasPipes {
		return
	}
	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(6).Children(func() {
		if hasTests {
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
					v.Text(j.FormatExtraInfo()).FontSize(11).Muted().Shrink(0)
					if u := j.UserDisplay(); u != "" {
						v.Text(u).FontSize(11).Muted().Shrink(0)
					}
					if j.CreationTime != "" {
						v.Text(gitlab.FormatDateTime(j.CreationTime)).FontSize(11).Muted().Shrink(0)
					}
				})
			}
			return
		}

		// Standard GitLab Pipelines fallback
		components.Row(func() {
			arrow := "▸"
			if state.testsOpen {
				arrow = "▾"
			}
			if components.Hand(components.LabelButton(fmt.Sprintf("%s 相关的流水线 (%d)", arrow, len(tab.GitLabPipelines)), "切换相关的流水线").Ghost().Height(28).PadX(4)).Clicked() {
				state.testsOpen = !state.testsOpen
			}
			counts := map[string]int{}
			for _, p := range tab.GitLabPipelines {
				counts[p.Status]++
			}
			for _, st := range []string{"running", "success", "failed", "pending", "canceled"} {
				if counts[st] > 0 {
					renderMRBadge(fmt.Sprintf("%s %d", st, counts[st]), st)
				}
			}
			v.Spacer()
		})
		if !state.testsOpen {
			return
		}
		for idx, p := range tab.GitLabPipelines {
			v.Key(fmt.Sprintf("gl-pipe-%d-%d", p.ID, idx))
			pipe := p
			v.Row().FillWidth().Background(theme.White).Radius(6).PadX(10).PadY(6).Items(v.Center).Gap(8).Children(func() {
				renderMRBadge(pipe.Status, pipe.Status)
				label := fmt.Sprintf("#%d  %s", pipe.ID, pipe.Ref)
				btn := components.Hoverable(
					v.ButtonBase(fmt.Sprintf("打开流水线 %d", pipe.ID)).Basis(0).Grow(1).Radius(4).PadX(4).PadY(2),
					theme.Hover, theme.Press,
				).Children(func() {
					v.Text(label).FontSize(13).Color(theme.Accent).Ellipsis()
				})
				if btn.Clicked() && pipe.WebURL != "" {
					m.openExternal(pipe.WebURL)
				}
				if pipe.Source != "" {
					v.Text(pipe.Source).FontSize(11).Muted().Shrink(0)
				}
				ts := pipe.UpdatedAt
				if ts == "" {
					ts = pipe.CreatedAt
				}
				if ts != "" {
					v.Text(gitlab.FormatDateTime(ts)).FontSize(11).Muted().Shrink(0)
				}
			})
		}
	})
}
