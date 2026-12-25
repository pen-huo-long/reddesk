package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

var (
	detailRefreshIcon = gfx.Icon{ViewBox: 24, Stroke: 2.1, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(20, 12), gfx.LineTo(17.7, 6.3), gfx.LineTo(12, 4), gfx.LineTo(6.8, 5.8), gfx.LineTo(4.4, 9.2),
		gfx.MoveTo(4, 12), gfx.LineTo(6.3, 17.7), gfx.LineTo(12, 20), gfx.LineTo(17.2, 18.2), gfx.LineTo(19.6, 14.8),
		gfx.MoveTo(4.4, 5), gfx.LineTo(4.4, 9.2), gfx.LineTo(8.5, 9.2),
		gfx.MoveTo(19.6, 19), gfx.LineTo(19.6, 14.8), gfx.LineTo(15.5, 14.8),
	}}
	detailExternalIcon = gfx.Icon{ViewBox: 24, Stroke: 2.1, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(14, 4), gfx.LineTo(20, 4), gfx.LineTo(20, 10),
		gfx.MoveTo(20, 4), gfx.LineTo(10, 14),
		gfx.MoveTo(17, 13), gfx.LineTo(17, 19.5), gfx.LineTo(4.5, 19.5), gfx.LineTo(4.5, 7), gfx.LineTo(11, 7),
	}}
	detailEditIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(4, 20), gfx.LineTo(5, 15.5), gfx.LineTo(16.2, 4.3), gfx.LineTo(19.7, 7.8), gfx.LineTo(8.5, 19), gfx.ClosePath(),
		gfx.MoveTo(14, 6.5), gfx.LineTo(17.5, 10),
	}}
	detailClockIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 3.5), gfx.LineTo(18, 6), gfx.LineTo(20.5, 12), gfx.LineTo(18, 18),
		gfx.LineTo(12, 20.5), gfx.LineTo(6, 18), gfx.LineTo(3.5, 12), gfx.LineTo(6, 6), gfx.ClosePath(),
		gfx.MoveTo(12, 7.5), gfx.LineTo(12, 12), gfx.LineTo(15.5, 14),
	}}
	detailCommentIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(4, 4.5), gfx.LineTo(20, 4.5), gfx.LineTo(20, 16.5), gfx.LineTo(9, 16.5),
		gfx.LineTo(4.5, 20), gfx.LineTo(4.5, 16.5), gfx.LineTo(4, 16.5), gfx.ClosePath(),
	}}
	detailTopIcon = gfx.Icon{ViewBox: 24, Stroke: 2.2, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 19), gfx.LineTo(12, 5),
		gfx.MoveTo(5, 12), gfx.LineTo(12, 5), gfx.LineTo(19, 12),
	}}
	detailLinkIcon = gfx.Icon{ViewBox: 24, Stroke: 2.0, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(10, 13), gfx.CubicTo(11.3, 14.3, 13.5, 14.3, 14.8, 13),
		gfx.LineTo(18.3, 9.5), gfx.CubicTo(19.6, 8.2, 19.6, 6.0, 18.3, 4.7),
		gfx.CubicTo(17.0, 3.4, 14.8, 3.4, 13.5, 4.7), gfx.LineTo(11.8, 6.4),
		gfx.MoveTo(14, 11), gfx.CubicTo(12.7, 9.7, 10.5, 9.7, 9.2, 11),
		gfx.LineTo(5.7, 14.5), gfx.CubicTo(4.4, 15.8, 4.4, 18.0, 5.7, 19.3),
		gfx.CubicTo(7.0, 20.6, 9.2, 20.6, 10.5, 19.3), gfx.LineTo(12.2, 17.6),
	}}
)

func detailIconAction(icon gfx.Icon, label string, disabled bool) v.Box {
	return detailIconActionTip(icon, label, label, disabled)
}

func detailIconActionTip(icon gfx.Icon, label, tip string, disabled bool) v.Box {
	color := theme.InkMuted
	if disabled {
		color = theme.Border
	}
	return components.IconButton(components.IconButtonSpec{
		Label:     label,
		Icon:      icon,
		Size:      30,
		IconSize:  16,
		Radius:    6,
		Bg:        theme.White,
		HoverBg:   theme.Hover,
		PressBg:   theme.Press,
		Ink:       color,
		Tooltip:   tip,
		Disabled:  disabled,
		SkipFocus: true,
	})
}

func (m *model) externalLinkIconAction(target string, onBeforeOpen func()) {
	target = strings.TrimSpace(target)
	if target == "" {
		return
	}
	btn := detailIconActionTip(detailExternalIcon, "浏览器打开", "浏览器打开（右键复制链接）", false)
	if btn.Clicked() {
		if onBeforeOpen != nil {
			onBeforeOpen()
		}
		m.openExternal(target)
	}
	v.ContextMenu(btn, func(menu *v.MenuItems) {
		if menu.Item("复制链接").Clicked() {
			if v.SetClipboardText(target) == nil {
				m.showToast("已复制链接")
			}
		}
	})
}

func detailIconTextAction(icon gfx.Icon, text, label string, primary bool) v.Box {
	bg := theme.White
	border := theme.Border
	fg := theme.InkMuted
	hoverBg := theme.Hover
	pressBg := theme.Press
	if primary {
		bg = theme.Accent
		border = theme.Accent
		fg = theme.White
		hoverBg = theme.Accent
		pressBg = theme.Accent
	}
	b := v.ButtonBase(label).Height(30).PadX(10).Radius(6).Background(bg).Border(1, border)
	return components.Hoverable(b, hoverBg, pressBg).Children(func() {
		v.Row().FillHeight().Items(v.Center).Gap(5).Children(func() {
			v.Icon(icon).Size(14, 14).Color(fg)
			v.Text(text).FontSize(13).Color(fg)
		})
	})
}

func clearHeadingHighlight(state *tabViewState) {
	if state == nil {
		return
	}
	state.highlightHeadingIdx = -1
	state.pinHeading = false
	state.pinHeadingHasApplied = false
}

func clearNoteHighlight(state *tabViewState) {
	if state == nil {
		return
	}
	state.highlightNote = 0
	state.pinNote = false
	state.pinNoteHasApplied = false
	clearHeadingHighlight(state)
}

func (m *model) renderBackToTopButton(scroll v.Box, state *tabViewState, scrollKey string) {
	pst := scroll.ScrollState()
	if pst == nil || pst.Offset <= 120 {
		return
	}
	v.Row().Fill().Items(v.End).Justify(v.End).PadRight(24).PadBottom(16).Children(func() {
		btn := components.Hoverable(
			v.ButtonBase("回到顶部").Size(36, 36).Radius(18).Background(theme.White).Border(1, theme.Border).Tooltip("回到顶部"),
			theme.Blue, theme.BlueHover,
		).Children(func() {
			v.Row().Fill().Items(v.Center).Justify(v.Center).Children(func() {
				v.Icon(detailTopIcon).Size(16, 16).Color(theme.Accent)
			})
		})
		if btn.Clicked() {
			clearNoteHighlight(state)
			state.jumpToNote = 0
			state.jumpToComments = 0
			state.scrollToBottom = 0
			state.jumpToHeadingFrames = 0
			state.jumpToHeadingIdx = -1
			state.hasPending = false
			pst.ScrollTo(0)
			state.scrollOffset[scrollKey] = 0
			if scrollKey == "Wiki" {
				state.lastWikiScroll = 0
			} else {
				state.lastUnifiedScroll = 0
			}
		}
	})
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
		branchMRs: func() map[string]gitlab.MergeRequest {
			if tab != nil {
				return tab.GitLabPrimaryMR
			}
			return nil
		}(),
		branchMRVer: func() int {
			if tab != nil {
				return tab.GitLabVer
			}
			return 0
		}(),
		dark: theme.Dark,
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

func (m *model) contentView(tab *workbench.Tab) {
	if tab == nil {
		return
	}
	state := m.viewState(tab.Key)
	if state.read.parent != tab.DetailContext || state.read.docs == nil {
		state.read.reset(tab.DetailContext)
		state.historyKey = historyCacheKey{}
		state.headingOffsets = make(map[int]float32)
		state.headingAnchorIndex = make(map[string]int)
		state.pageHeadings = nil
		state.jumpToHeadingIdx = -1
		state.highlightHeadingIdx = -1
		state.jumpToHeadingFrames = 0
		state.pinHeading = false
		state.pinHeadingHasApplied = false
	}
	state.read.beginFrame()
	defer state.read.endFrame()
	if m.lastContentKey != tab.Key {
		if prev := m.views[m.lastContentKey]; prev != nil {
			clearNoteHighlight(prev)
			prev.read.dropVideo()
		}
		m.lastContentKey = tab.Key
		state.enterGen++
		m.touchWarmReadTab(tab.Key)
		scrollKey := "统一"
		if tab.Kind == workbench.TabWiki {
			scrollKey = "Wiki"
		}
		if !state.hasPending && state.jumpToNote == 0 && state.jumpToComments == 0 && state.scrollToBottom == 0 && tab.PendingNote == 0 {
			if saved := state.scrollOffset[scrollKey]; saved > 0 {
				state.hasPending = true
				state.pendingSubTab = scrollKey
				state.pendingScroll = saved
			}
		}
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
			v.TextSelectionArea(&state.breadcrumbSelection).Basis(0).Grow(1).Children(func() {
				v.Text(breadcrumb).Color(theme.Accent).Bold().Ellipsis()
			})
			refreshTip := "刷新"
			if !tab.LastSyncedAt.IsZero() {
				refreshTip = "刷新（上次同步 " + tab.LastSyncedAt.Local().Format("15:04") + "）"
			}
			if detailIconActionTip(detailRefreshIcon, "刷新", refreshTip, tab.Loading).Clicked() {
				clearNoteHighlight(state)
				m.ReloadTab(tab.Key)
			}
			if target := m.TabWebURL(tab); target != "" {
				m.externalLinkIconAction(target, func() {
					clearNoteHighlight(state)
				})
			}
			if tab.Wiki.Title != "" {
				wikiEditOpen := m.WikiDraft(tab.Key).Open
				if detailIconTextAction(detailEditIcon, "编辑", "编辑 Wiki", wikiEditOpen).Clicked() {
					clearNoteHighlight(state)
					if wikiEditOpen {
						m.requestCancelWikiEdit(tab.Key)
					} else {
						m.OpenWikiEdit(tab)
					}
				}
			}
			if tab.Issue.ID > 0 {
				editOpen := m.EditDraft(tab.Issue.ID).Open
				if detailIconTextAction(detailEditIcon, "编辑", "编辑工单", editOpen).Clicked() {
					clearNoteHighlight(state)
					if editOpen {
						m.requestCancelIssueEdit(tab.Issue.ID)
					} else {
						m.CloseTimeEntry(tab.Issue.ID)
						m.OpenIssueEdit(tab.Issue)
					}
				}
				timeOpen := m.TimeDraft(tab.Issue.ID).Open
				if detailIconTextAction(detailClockIcon, "登记工时", "登记工时", timeOpen).Clicked() {
					clearNoteHighlight(state)
					if timeOpen {
						m.CloseTimeEntry(tab.Issue.ID)
					} else {
						// 在编辑界面点击登记工时：保留编辑草稿并立即切出工时面板
						m.HideIssueEdit(tab.Issue.ID)
						m.OpenTimeEntry(tab.Issue)
					}
				}
				if detailIconTextAction(detailMRIcon, "关联 MR", "关联 MR", m.GitLabLister != nil && m.GitLabLister.Open && m.GitLabLister.IssueID == tab.Issue.ID).Clicked() {
					clearNoteHighlight(state)
					m.OpenGitLabLister(tab.Issue, false)
				}
				if detailIconTextAction(detailCommentIcon, "评论", "写评论", false).Clicked() {
					clearNoteHighlight(state)
					// 在编辑界面点击写评论：保留编辑草稿并跳到页面底部展开评论输入区
					m.HideIssueEdit(tab.Issue.ID)
					m.CloseTimeEntry(tab.Issue.ID)
					state.commentComposerOpen = true
					state.scrollToBottom = 3
				}
			}
			v.Checkbox(&state.raw, "原文")
		})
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
		if state.pageHeadings == nil {
			state.indexHeadings(tab)
		}
		if tab.PendingAnchor != "" {
			if idx, ok := lookupHeadingAnchorIndex(state.headingAnchorIndex, tab.PendingAnchor); ok {
				state.jumpHeading(idx)
				state.raw = false
			}
			tab.PendingAnchor = ""
		}
		rctx := m.richContextFor(tab)
		if w := tab.Wiki; w.Title != "" {
			if m.WikiDraft(tab.Key).Open {
				m.wikiEditPanel(tab)
				return
			}
			v.TextSelectionArea(&state.headerSelection).FillWidth().Gap(6).Children(func() {
				if len(w.Ancestors) > 0 {
					v.Flow().FillWidth().Items(v.Center).Gap(4).Children(func() {
						for _, anc := range w.Ancestors {
							display := formatWikiDisplayTitle(anc)
							target := anc
							btn := components.Hand(
								components.LabelButton(display, "上级 Wiki "+target).Ghost().Height(22).PadX(4),
							)
							if btn.Clicked() {
								m.navigateToRow(r.Row{Kind: "Wiki", Project: tab.Row.Project, Wiki: target, Title: display}, true)
							}
							v.Text("»").FontSize(13).Muted()
						}
					})
				}
				v.Wrap(w.Title).FontSize(23).Bold().FillWidth()
				components.Small(fmt.Sprintf("版本 %d    ·    %s    ·    %s", w.Version, w.Author.Name, date(w.Updated)))
			})
			v.Divider()
			v.Key(tab.Key)
			var wikiScroll v.Box
			var wikiHeadingBoxes []headingBoxRef
			v.Stack().Basis(0).Grow(1).FillWidth().Children(func() {
				wikiScroll = v.Scroll().Fill().AlwaysScrollbars().PadRight(12)
				m.bindTabScroll(wikiScroll, state, "Wiki", !tab.Loading)
				if pst := wikiScroll.ScrollState(); pst != nil {
					state.activeScrollOffset = pst.Offset
					if pst.Offset != state.lastWikiScroll {
						diff := pst.Offset - state.lastWikiScroll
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
						if state.jumpToHeadingFrames == 0 && (state.highlightHeadingIdx >= 0 || state.pinHeading) {
							refOff := state.lastWikiScroll
							if state.pinHeadingHasApplied {
								refOff = state.pinHeadingApplied
							}
							pd := pst.Offset - refOff
							if pd < 0 {
								pd = -pd
							}
							if pd > 12 {
								clearHeadingHighlight(state)
							}
						}
						state.lastWikiScroll = pst.Offset
					}
					if state.jumpToHeadingFrames > 0 && state.jumpToHeadingIdx >= 0 {
						if off, ok := state.headingOffsets[state.jumpToHeadingIdx]; ok && pst.Max() > 0 {
							target := min(max(off-12, 0), pst.Max())
							pst.ScrollTo(target)
							state.activeScrollOffset = target
							state.scrollOffset["Wiki"] = target
							state.lastWikiScroll = target
							state.pinHeadingApplied = target
							state.pinHeadingHasApplied = true
							state.jumpToHeadingFrames--
						} else if state.jumpToHeadingFrames > 1 {
							state.jumpToHeadingFrames--
						} else {
							state.jumpToHeadingFrames = 0
						}
					}
				}
				wikiScroll.Draw(func(d *v.DrawContext) {
					state.scrollTopY = d.Rect.Y
					state.activeScrollTopY = d.Rect.Y
					if d.Rect.Width > 0 {
						state.contentWidth = d.Rect.Width - 12
					}
					curOff := state.activeScrollOffset
					if cur := wikiScroll.ScrollState(); cur != nil {
						curOff = cur.Offset
						state.activeScrollOffset = curOff
					}
					if len(wikiHeadingBoxes) > 0 {
						if state.headingOffsets == nil {
							state.headingOffsets = make(map[int]float32)
						}
						for _, hb := range wikiHeadingBoxes {
							state.headingOffsets[hb.idx] = curOff + (hb.box.Rect().Y - d.Rect.Y)
						}
					}
					if state.jumpToHeadingFrames > 0 {
						d.Frame.RequestRelayout()
					}
				})
				wikiScroll.Children(func() {
					v.TextSelectionArea(&state.selection).FillWidth().Gap(10).Children(func() {
						m.richWithHeadings(state, "Wiki", w.Text, rctx, w.Attachments, func(hb headingBoxRef) {
							wikiHeadingBoxes = append(wikiHeadingBoxes, hb)
						})
						m.attachmentsSection(state, w.Attachments)
						v.Row().Height(68).Shrink(0)
					})
				})
				m.renderBackToTopButton(wikiScroll, state, "Wiki")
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

		if state.historyKey.issueID != x.ID || state.historyKey.updated != x.Updated || state.historyKey.journalCount != len(x.Journals) {
			state.commentCount = 0
			for _, j := range x.Journals {
				if strings.TrimSpace(j.Notes) != "" {
					state.commentCount++
				}
			}
		}
		activityCount := state.commentCount
		if state.showActivity {
			activityCount = len(x.Journals)
		}
		if tab.PendingNote > 0 {
			clearHeadingHighlight(state)
			state.jumpToHeadingFrames = 0
			state.notes = ""
			state.targetNote = tab.PendingNote
			state.highlightNote = tab.PendingNote
			state.jumpToNote = 6
			state.pinNote = true
			state.pinNoteHasApplied = false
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
				clearNoteHighlight(state)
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
				clearNoteHighlight(state)
				state.jumpToNote = 0
				state.jumpToComments = 3
			}
			v.Spacer()
		})
		v.Divider()
		v.Key(tab.Key + "/unified")
		var scroll v.Box
		var issueHeadingBoxes []headingBoxRef
		var history historyFrame
		v.Stack().Basis(0).Grow(1).FillWidth().Children(func() {
			scroll = v.Scroll().Fill().AlwaysScrollbars().PadRight(12)
			m.bindTabScroll(scroll, state, "统一", !tab.Loading)
			if pst := scroll.ScrollState(); pst != nil {
				state.activeScrollOffset = pst.Offset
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
					// 非自动定位期间，用户滚动页面超过阈值即取消 note/heading 高亮与锚定
					if state.jumpToNote == 0 && state.scrollToBottom == 0 && state.jumpToComments == 0 && state.jumpToHeadingFrames == 0 {
						if state.highlightNote > 0 || state.pinNote {
							refOff := state.lastUnifiedScroll
							if state.pinNoteHasApplied {
								refOff = state.pinNoteApplied
							}
							pd := pst.Offset - refOff
							if pd < 0 {
								pd = -pd
							}
							if pd > 12 {
								clearNoteHighlight(state)
							}
						}
						if state.highlightHeadingIdx >= 0 || state.pinHeading {
							refOff := state.lastUnifiedScroll
							if state.pinHeadingHasApplied {
								refOff = state.pinHeadingApplied
							}
							pd := pst.Offset - refOff
							if pd < 0 {
								pd = -pd
							}
							if pd > 12 {
								clearHeadingHighlight(state)
							}
						}
					}
					state.lastUnifiedScroll = pst.Offset
				}
				if state.scrollToBottom > 0 {
					if pst.Max() > 0 {
						target := pst.Max()
						pst.ScrollTo(target)
						state.scrollOffset["统一"] = target
						state.lastUnifiedScroll = target
					}
					state.scrollToBottom--
				} else if state.jumpToNote > 0 {
					if state.noteOffset >= 0 && state.noteTopY > 0 {
						target := min(max(state.noteOffset-12, 0), pst.Max())
						pst.ScrollTo(target)
						state.scrollOffset["统一"] = target
						state.lastUnifiedScroll = target
						state.pinNoteApplied = target
						state.pinNoteHasApplied = true
					}
					state.jumpToNote--
				} else if state.jumpToHeadingFrames > 0 && state.jumpToHeadingIdx >= 0 {
					if off, ok := state.headingOffsets[state.jumpToHeadingIdx]; ok && pst.Max() > 0 {
						target := min(max(off-12, 0), pst.Max())
						pst.ScrollTo(target)
						state.activeScrollOffset = target
						state.scrollOffset["统一"] = target
						state.lastUnifiedScroll = target
						state.pinHeadingApplied = target
						state.pinHeadingHasApplied = true
						state.jumpToHeadingFrames--
					} else if state.jumpToHeadingFrames > 1 {
						state.jumpToHeadingFrames--
					} else {
						state.jumpToHeadingFrames = 0
					}
				} else if state.jumpToComments > 0 {
					if state.commentsOffset >= 0 && state.commentsTopY > 0 {
						target := min(max(state.commentsOffset-8, 0), pst.Max())
						pst.ScrollTo(target)
						state.scrollOffset["统一"] = target
						state.lastUnifiedScroll = target
					}
					state.jumpToComments--
				}
			}
			scroll.Draw(func(d *v.DrawContext) {
				state.scrollTopY = d.Rect.Y
				state.activeScrollTopY = d.Rect.Y
				if d.Rect.Width > 0 {
					state.contentWidth = d.Rect.Width - 12
				}
				curOff := state.activeScrollOffset
				if cur := scroll.ScrollState(); cur != nil {
					curOff = cur.Offset
					state.activeScrollOffset = curOff
				}
				history.measure(d, state, scroll.ScrollState())
				if len(issueHeadingBoxes) > 0 {
					if state.headingOffsets == nil {
						state.headingOffsets = make(map[int]float32)
					}
					for _, hb := range issueHeadingBoxes {
						state.headingOffsets[hb.idx] = curOff + (hb.box.Rect().Y - d.Rect.Y)
					}
				}
				if state.scrollToBottom > 0 || state.jumpToComments > 0 || state.jumpToNote > 0 || state.jumpToHeadingFrames > 0 {
					d.Frame.RequestRelayout()
				}
			})
			scroll.Children(func() {
				v.TextSelectionArea(&state.selection).FillWidth().Gap(historyGap).Children(func() {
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
							renderExtra := func(it attrItem) func() {
								if isBranchFieldName(it.k) {
									return func() { m.renderBranchFieldValue(tab, it.v) }
								}
								return func() { v.Wrap(value(it.v)) }
							}
							if i+1 < len(primaryExtra) {
								pairRow(primaryExtra[i].k, renderExtra(primaryExtra[i]), primaryExtra[i+1].k, renderExtra(primaryExtra[i+1]))
							} else {
								attrRow(primaryExtra[i].k, renderExtra(primaryExtra[i]))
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
										pair(detailFields[i].Name, m.formatCustomFieldDisplay(x, detailFields[i]), detailFields[i+1].Name, m.formatCustomFieldDisplay(x, detailFields[i+1]))
									} else {
										attr(detailFields[i].Name, m.formatCustomFieldDisplay(x, detailFields[i]))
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
					m.richWithHeadings(state, "描述", x.Description, rctx, x.Attachments, func(hb headingBoxRef) {
						issueHeadingBoxes = append(issueHeadingBoxes, hb)
					})

					// 2.5 检查列表（Redmine Checklists 插件数据，支持勾选与默认折叠）
					if len(x.Checklists) > 0 {
						v.Divider()
						m.checklistsSection(state, x)
					}

					// 3. 附件区（默认收起，点击展开/收起单行条目列表；图片悬停预览）
					m.attachmentsSection(state, x.Attachments)

					// 4. 子任务与相关的问题（单行紧凑列表，默认展开，允许手动折叠）
					v.Divider()
					m.relationsSection(state, x)

					// 4.5 关联的 GitLab MR 与测试/流水线
					m.gitlabMRsSection(state, tab)
					m.gitlabTestsSection(state, tab)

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
					historyCtx := rctx
					historyCtx.onHeading = func(hb headingBoxRef) { issueHeadingBoxes = append(issueHeadingBoxes, hb) }
					history = m.historyList(scroll, state, x, historyCtx)

					// 6. 页面最底部评论输入区（默认折叠为入口条，点击展开编辑框）
					draft := m.CommentDraft(x.ID)
					hasDraft := strings.TrimSpace(draft.Notes) != "" || len(draft.Attachments) > 0 || draft.Err != "" || draft.Submitting
					if state.commentComposerOpen || hasDraft {
						m.commentComposer(state, x, rctx)
					} else {
						v.Row().FillWidth().Background(theme.Faint).Radius(8).PadX(12).PadY(10).Items(v.Center).Gap(10).Children(func() {
							components.Small("点击右侧按钮展开评论输入区")
							v.Spacer()
							if detailIconTextAction(detailCommentIcon, "评论", "展开写评论", false).Clicked() {
								state.commentComposerOpen = true
								state.scrollToBottom = 3
							}
						})
					}
					v.Row().Height(68).Shrink(0)
				})
			})
			m.renderBackToTopButton(scroll, state, "统一")
		})
	})
	if state.anchorMenuOpen && state.anchorMenuFrag != "" {
		v.MenuAt(&state.anchorMenuOpen, state.anchorMenuAt, func(menu *v.MenuItems) {
			if menu.Item("复制链接").Clicked() {
				m.copyDetailLink(state.anchorMenuFrag)
			}
		})
	}
}
