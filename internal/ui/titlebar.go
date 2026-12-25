package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/linkrouter"
	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

var (
	tabCloseIcon = gfx.Icon{ViewBox: 24, Stroke: 2.5, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(18, 6), gfx.LineTo(6, 18), gfx.MoveTo(6, 6), gfx.LineTo(18, 18),
	}}
	tabPinIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 17), gfx.LineTo(12, 22),
		gfx.MoveTo(9, 4), gfx.LineTo(15, 4),
		gfx.LineTo(14, 10), gfx.LineTo(17, 13),
		gfx.LineTo(7, 13), gfx.LineTo(10, 10), gfx.ClosePath(),
	}}
	tabHomeIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(3, 10.5), gfx.LineTo(12, 3), gfx.LineTo(21, 10.5),
		gfx.MoveTo(5.5, 9.5), gfx.LineTo(5.5, 20), gfx.LineTo(18.5, 20), gfx.LineTo(18.5, 9.5),
		gfx.MoveTo(9.5, 20), gfx.LineTo(9.5, 14), gfx.LineTo(14.5, 14), gfx.LineTo(14.5, 20),
	}}
	titleSearchIcon = gfx.Icon{ViewBox: 24, Stroke: 2.2, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(10.5, 4), gfx.LineTo(15.1, 5.9), gfx.LineTo(17, 10.5),
		gfx.LineTo(15.1, 15.1), gfx.LineTo(10.5, 17), gfx.LineTo(5.9, 15.1),
		gfx.LineTo(4, 10.5), gfx.LineTo(5.9, 5.9), gfx.ClosePath(),
		gfx.MoveTo(15.2, 15.2), gfx.LineTo(20, 20),
	}}
	titleHistoryIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(4, 12), gfx.LineTo(6.3, 7), gfx.LineTo(12, 5), gfx.LineTo(17.1, 7.1),
		gfx.LineTo(19, 12), gfx.LineTo(17.1, 16.9), gfx.LineTo(12, 19), gfx.LineTo(5.5, 16),
		gfx.MoveTo(3.5, 7.5), gfx.LineTo(4, 12), gfx.LineTo(8.5, 11),
		gfx.MoveTo(12, 8.5), gfx.LineTo(12, 12.5), gfx.LineTo(15, 14.5),
	}}
	titleListIcon = gfx.Icon{ViewBox: 24, Stroke: 2.2, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(4, 6), gfx.LineTo(6, 6), gfx.MoveTo(9, 6), gfx.LineTo(20, 6),
		gfx.MoveTo(4, 12), gfx.LineTo(6, 12), gfx.MoveTo(9, 12), gfx.LineTo(20, 12),
		gfx.MoveTo(4, 18), gfx.LineTo(6, 18), gfx.MoveTo(9, 18), gfx.LineTo(20, 18),
	}}
	titlePlusIcon = gfx.Icon{ViewBox: 24, Stroke: 2.3, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 5), gfx.LineTo(12, 19),
		gfx.MoveTo(5, 12), gfx.LineTo(19, 12),
	}}
	titleChevronDownIcon = gfx.Icon{ViewBox: 24, Stroke: 2.3, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(6, 9), gfx.LineTo(12, 15), gfx.LineTo(18, 9),
	}}
	titleChevronLeftIcon = gfx.Icon{ViewBox: 24, Stroke: 2.3, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(15, 6), gfx.LineTo(9, 12), gfx.LineTo(15, 18),
	}}
	titleChevronRightIcon = gfx.Icon{ViewBox: 24, Stroke: 2.3, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(9, 6), gfx.LineTo(15, 12), gfx.LineTo(9, 18),
	}}
	titleGitHubIcon = gfx.Icon{ViewBox: 24, Stroke: 1.9, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 3), gfx.LineTo(18.4, 5.6), gfx.LineTo(21, 12),
		gfx.LineTo(18.4, 18.4), gfx.LineTo(12, 21), gfx.LineTo(5.6, 18.4),
		gfx.LineTo(3, 12), gfx.LineTo(5.6, 5.6), gfx.ClosePath(),
		gfx.MoveTo(9.5, 20.4), gfx.LineTo(9.5, 16), gfx.LineTo(10.5, 15),
		gfx.LineTo(7.8, 13.8), gfx.LineTo(7.5, 10.6), gfx.LineTo(8.5, 7.0),
		gfx.LineTo(10.5, 8.0), gfx.LineTo(13.5, 8.0), gfx.LineTo(15.5, 7.0),
		gfx.LineTo(16.5, 10.6), gfx.LineTo(16.2, 13.8), gfx.LineTo(13.5, 15),
		gfx.LineTo(14.5, 16), gfx.LineTo(14.5, 20.4),
		gfx.MoveTo(9.5, 17.6), gfx.LineTo(6.6, 16.8),
	}}
	logoCheckIcon = gfx.Icon{ViewBox: 128, Stroke: 11, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(47, 64), gfx.LineTo(59, 76), gfx.LineTo(82, 51),
	}}
	titleUpdateIcon = gfx.Icon{ViewBox: 24, Stroke: 2.3, Cap: gfx.CapButt, Join: gfx.JoinMiter, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 4), gfx.LineTo(12, 15),
		gfx.MoveTo(7.5, 10.5), gfx.LineTo(12, 15), gfx.LineTo(16.5, 10.5),
		gfx.MoveTo(5, 19), gfx.LineTo(19, 19),
	}}
	titleMoonIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(19.5, 14.2), gfx.LineTo(15.6, 13.8), gfx.LineTo(12.2, 11.4),
		gfx.LineTo(10.6, 8.0), gfx.LineTo(10.8, 4.5), gfx.LineTo(6.4, 7.2),
		gfx.LineTo(4.5, 12), gfx.LineTo(6.7, 17.3), gfx.LineTo(12, 19.5),
		gfx.LineTo(16.8, 17.7), gfx.ClosePath(),
	}}
	titleSunIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapButt, Join: gfx.JoinBevel, Commands: []gfx.PathCommand{
		gfx.MoveTo(12, 8), gfx.LineTo(14.8, 9.2), gfx.LineTo(16, 12),
		gfx.LineTo(14.8, 14.8), gfx.LineTo(12, 16), gfx.LineTo(9.2, 14.8),
		gfx.LineTo(8, 12), gfx.LineTo(9.2, 9.2), gfx.ClosePath(),
		gfx.MoveTo(12, 2.5), gfx.LineTo(12, 4.8),
		gfx.MoveTo(12, 19.2), gfx.LineTo(12, 21.5),
		gfx.MoveTo(2.5, 12), gfx.LineTo(4.8, 12),
		gfx.MoveTo(19.2, 12), gfx.LineTo(21.5, 12),
		gfx.MoveTo(5.3, 5.3), gfx.LineTo(6.9, 6.9),
		gfx.MoveTo(17.1, 17.1), gfx.LineTo(18.7, 18.7),
		gfx.MoveTo(18.7, 5.3), gfx.LineTo(17.1, 6.9),
		gfx.MoveTo(6.9, 17.1), gfx.LineTo(5.3, 18.7),
	}}
)

func drawAppLogo(d *v.DrawContext) {
	r := d.Rect
	d.Canvas.FillGradient(r, r.Width*0.24, 140, []gfx.GradientStop{
		gfx.Stop(0, gfx.RGB(255, 99, 86)),
		gfx.Stop(1, gfx.RGB(191, 21, 59)),
	})
	padX := r.Width * 0.21
	padY := r.Height * 0.19
	card := gfx.Rect{
		X:      r.X + padX,
		Y:      r.Y + padY,
		Width:  r.Width - 2*padX,
		Height: r.Height - 2*padY,
	}
	d.Canvas.Rounded(card, r.Width*0.09, theme.White)
	d.Canvas.DrawIcon(logoCheckIcon, r, gfx.RGB(218, 37, 67))
}

func (m *model) titlebar() {
	leading, trailing := v.TitlebarInsets()
	padL := max(float32(14), leading+10)
	padR := max(float32(14), trailing+10)
	var quickJumpAnchor v.Box

	v.Row().FillWidth().Height(titlebarHeight).Background(theme.Faint).PadLeft(padL).PadRight(padR).Items(v.Center).Gap(8).MovesWindow().Children(func() {
		if !m.Connected() {
			v.Spacer()
			return
		}

		permCount := 0
		for permCount < len(m.Tabs) && m.Tabs[permCount].Permanent() {
			permCount++
		}
		ev := m.strip.takeEvent()
		switch ev.kind {
		case tabActionActivate:
			m.updates.modalOpen = false
			m.updates.settingsOpen = false
			if m.NewIssue != nil && !m.NewIssue.Submitting {
				m.CloseNewIssue()
			}
			m.navigateToTab(ev.key)
		case tabActionClose:
			m.closeTab(ev.key, false)
		case tabActionContext:
			m.tabCtxKey = ev.key
			m.tabCtxRect = ev.rect
			m.tabCtxMenu = true
		case tabActionMove:
			m.MoveTab(ev.key, permCount+ev.target)
		}

		activeKey := ""
		if !m.IsSearchActive() && !m.updates.modalOpen && !m.updates.settingsOpen {
			if active := m.ActiveTab(); active != nil {
				activeKey = active.Key
			}
		}

		// 1. 独立固定在最左侧的永久标签（我的工作台）
		for i := range permCount {
			pt := m.Tabs[i]
			selected := pt.Key == activeKey
			bg := theme.Faint
			hoverBg := theme.Blue
			ink := theme.InkMuted
			if selected {
				bg = theme.White
				hoverBg = theme.White
				ink = theme.Accent
			}
			pLabel := pt.Title
			if pLabel == "" {
				pLabel = pt.Key
			}
			pBtn := components.Hoverable(
				v.ButtonBase(pLabel).Height(tabStripHeight-4).PadX(10).Radius(7).Background(bg),
				hoverBg, theme.BlueHover,
			)
			if selected {
				pBtn = pBtn.Border(1, theme.Border)
			}
			pBtn = pBtn.HitWith(pBtn.N().ID, pLabel, gfx.HitOptions{
				Role:     gfx.RoleTab,
				Selected: selected,
			})
			pBtn = pBtn.Children(func() {
				v.Row().Items(v.Center).Gap(6).Children(func() {
					v.Row().Size(14, 14).Draw(func(d *v.DrawContext) {
						d.Canvas.DrawIcon(tabHomeIcon, d.Rect, ink)
					})
					v.Text(pLabel).FontSize(13).Bold().Color(ink)
				})
			})
			if pBtn.Clicked() {
				m.updates.modalOpen = false
				m.updates.settingsOpen = false
				if m.NewIssue != nil && !m.NewIssue.Submitting {
					m.CloseNewIssue()
				}
				m.navigateToTab(pt.Key)
			}
		}

		// 2. 向左滚动箭头（未到最左才显示，否则不占空间）
		otherTabs := m.Tabs[permCount:]
		if m.strip.canScrollLeft() {
			leftBtn := components.IconButton(components.IconButtonSpec{
				Label:     "向左滚动标签",
				Icon:      titleChevronLeftIcon,
				Width:     24,
				Height:    28,
				IconSize:  14,
				Bg:        theme.Faint,
				HoverBg:   theme.Hover,
				PressBg:   theme.Press,
				Ink:       theme.InkMuted,
				Tooltip:   "向左滚动一个标签",
				SkipFocus: true,
			})
			if leftBtn.Clicked() {
				m.strip.scrollBy(-180)
			}
		}

		// 3. 可滚动的其余标签区域
		m.strip.View(otherTabs, activeKey)

		// 4. 向右滚动箭头（未到最右才显示，否则不占空间）
		if m.strip.canScrollRight() {
			rightBtn := components.IconButton(components.IconButtonSpec{
				Label:     "向右滚动标签",
				Icon:      titleChevronRightIcon,
				Width:     24,
				Height:    28,
				IconSize:  14,
				Bg:        theme.Faint,
				HoverBg:   theme.Hover,
				PressBg:   theme.Press,
				Ink:       theme.InkMuted,
				Tooltip:   "向右滚动一个标签",
				SkipFocus: true,
			})
			if rightBtn.Clicked() {
				m.strip.scrollBy(180)
			}
		}

		if m.strip.overflow() {
			allBg := theme.Faint
			allHover := theme.Hover
			allInk := theme.InkMuted
			if m.allTabsMenu {
				allBg = theme.Blue
				allHover = theme.BlueHover
				allInk = theme.Accent
			}
			allTabsBtn := components.IconButton(components.IconButtonSpec{
				Label:     "全部标签",
				Icon:      titleChevronDownIcon,
				Size:      28,
				IconSize:  16,
				Bg:        allBg,
				HoverBg:   allHover,
				PressBg:   theme.Press,
				Ink:       allInk,
				Tooltip:   "全部标签",
				SkipFocus: true,
			})
			if allTabsBtn.Clicked() {
				m.allTabsMenu = !m.allTabsMenu
			}
			v.Menu(allTabsBtn, &m.allTabsMenu, func(menu *v.MenuItems) {
				menu.Align(v.End)
				menu.Label(fmt.Sprintf("全部标签 (%d)", len(m.Tabs)))
				menu.Separator()
				for _, t := range m.Tabs {
					label := t.Title
					if label == "" {
						label = t.Key
					}
					if t.Key == activeKey {
						label = "✓ " + label
					}
					if menu.Item(label).Clicked() {
						m.updates.modalOpen = false
						m.updates.settingsOpen = false
						if m.NewIssue != nil && !m.NewIssue.Submitting {
							m.CloseNewIssue()
						}
						m.strip.revealKey = t.Key
						m.navigateToTab(t.Key)
					}
				}
			})
		}

		newActive := m.NewIssue != nil && m.NewIssue.Open && !m.updates.modalOpen && !m.updates.settingsOpen
		listActive := false
		if !newActive && !m.IsSearchActive() && !m.updates.modalOpen && !m.updates.settingsOpen {
			if at := m.ActiveTab(); at != nil && at.Kind == workbench.TabIssueList {
				listActive = true
			}
		}
		listBg := theme.Faint
		listHover := theme.Hover
		listInk := theme.InkMuted
		if listActive {
			listBg = theme.Blue
			listHover = theme.BlueHover
			listInk = theme.Accent
		}
		listBtn := components.IconButton(components.IconButtonSpec{
			Label:     "问题列表",
			Icon:      titleListIcon,
			Size:      28,
			IconSize:  16,
			Bg:        listBg,
			HoverBg:   listHover,
			PressBg:   theme.Press,
			Ink:       listInk,
			Tooltip:   "问题列表",
			SkipFocus: true,
		})
		if listBtn.Clicked() {
			m.updates.modalOpen = false
			m.updates.settingsOpen = false
			if m.NewIssue != nil && !m.NewIssue.Submitting {
				m.CloseNewIssue()
			}
			cur := m.currentNavEntry()
			if cur.Key != "" {
				m.RecordNav(cur)
			}
			m.OpenDefaultIssueList()
		}

		newBg := theme.Faint
		newHover := theme.Hover
		newInk := theme.InkMuted
		newTip := "新建工单"
		if newActive {
			newBg = theme.Blue
			newHover = theme.BlueHover
			newInk = theme.Accent
			newTip = "关闭新建工单"
		}
		newBtn := components.IconButton(components.IconButtonSpec{
			Label:     "新建工单",
			Icon:      titlePlusIcon,
			Size:      28,
			IconSize:  16,
			Bg:        newBg,
			HoverBg:   newHover,
			PressBg:   theme.Press,
			Ink:       newInk,
			Tooltip:   newTip,
			SkipFocus: true,
		})
		if newBtn.Clicked() {
			m.updates.modalOpen = false
			m.updates.settingsOpen = false
			if newActive {
				m.CloseNewIssue()
			} else {
				m.OpenNewIssue(nil)
			}
		}

		searchActive := m.IsSearchActive() && !newActive && !m.updates.modalOpen && !m.updates.settingsOpen
		if m.quickJumpCtrl == nil {
			m.quickJumpCtrl = newQuickJumpTrigger()
		}
		canHoverOpen := !m.quickJumpOpen && !m.quickJumpDismissed && !m.IsSearchActive()
		hoverOpenSearch, clickedSearch := m.quickJumpCtrl.takeEvents()
		if hoverOpenSearch && canHoverOpen {
			m.quickJumpOpen = true
			m.quickJumpFocusFrames = 2
			m.quickJumpLeaveAt = 0
			m.quickJumpErr = ""
			canHoverOpen = false
		}
		if clickedSearch {
			m.quickJumpOpen = false
			m.quickJumpDismissed = true
			m.quickJumpFocusFrames = 0
			m.quickJumpLeaveAt = 0
			m.quickJumpErr = ""
			m.updates.modalOpen = false
			m.updates.settingsOpen = false
			if searchActive {
				m.CloseSearch()
			} else {
				if m.NewIssue != nil && !m.NewIssue.Submitting {
					m.CloseNewIssue()
				}
				m.navigateToSearch()
			}
			canHoverOpen = false
		}
		// 移除黑框 Tooltip，避免与快速跳转浮层重叠；使用 v.Control 避免声明期读取 Hovered() 破坏全站 paintKept()
		quickJumpAnchor = m.quickJumpCtrl.View(searchActive, canHoverOpen, &m.quickJumpAnchorRect, &m.quickJumpDismissed)

		if len(m.ClosedTabs) > 0 {
			recentBg := theme.Faint
			recentHover := theme.Hover
			recentInk := theme.InkMuted
			if m.recentMenu {
				recentBg = theme.Blue
				recentHover = theme.BlueHover
				recentInk = theme.Accent
			}
			recentBtn := components.IconButton(components.IconButtonSpec{
				Label:     "最近关闭",
				Icon:      titleHistoryIcon,
				Size:      28,
				IconSize:  16,
				Bg:        recentBg,
				HoverBg:   recentHover,
				PressBg:   theme.Press,
				Ink:       recentInk,
				Tooltip:   fmt.Sprintf("最近关闭 %d 个标签 (Ctrl+Shift+T)", len(m.ClosedTabs)),
				SkipFocus: true,
			})
			if recentBtn.Clicked() {
				m.recentMenu = !m.recentMenu
			}
			v.Menu(recentBtn, &m.recentMenu, func(menu *v.MenuItems) {
				menu.Align(v.End)
				menu.Label("恢复最近关闭的标签")
				menu.Separator()
				limit := min(len(m.ClosedTabs), 10)
				for i := range limit {
					c := m.ClosedTabs[i]
					if menu.Item(c.Title).Clicked() {
						m.updates.modalOpen = false
						m.updates.settingsOpen = false
						m.ReopenClosed(i)
					}
				}
				menu.Separator()
				if menu.Item("清空关闭历史").Destructive().Clicked() {
					m.ClearClosedTabs()
				}
			})
		}

		if m.updates.showBadge() {
			tag := m.updates.release.Tag
			updateBtn := components.Hoverable(
				v.ButtonBase("发现新版本").Height(28).PadX(9).Radius(14).Background(theme.Success).
					Tooltip("发现新版本 "+tag+"，点击查看更新日志"),
				theme.SuccessHover, theme.SuccessPress,
			).Children(func() {
				v.Row().Height(28).Items(v.Center).Gap(4).Children(func() {
					v.Row().Size(14, 14).Draw(func(d *v.DrawContext) {
						d.Canvas.DrawIcon(titleUpdateIcon, d.Rect, theme.White)
					})
					v.Text("更新 " + tag).FontSize(12).Bold().Color(theme.White)
				})
			})
			if updateBtn.Clicked() {
				m.updates.settingsOpen = false
				m.updates.modalOpen = true
			}
		}

		themeTip := "切换深色模式"
		themeIcon := titleMoonIcon
		if m.darkMode {
			themeTip = "切换浅色模式"
			themeIcon = titleSunIcon
		}
		themeBtn := components.IconButton(components.IconButtonSpec{
			Label:     "切换主题",
			Icon:      themeIcon,
			Size:      28,
			IconSize:  16,
			Bg:        theme.Faint,
			HoverBg:   theme.Hover,
			PressBg:   theme.Press,
			Ink:       theme.InkMuted,
			Tooltip:   themeTip,
			SkipFocus: true,
		})
		if themeBtn.Clicked() {
			m.setDarkMode(!m.darkMode, true)
		}

		githubURL := "https://github.com/pen-huo-long/reddesk"
		githubBtn := components.IconButton(components.IconButtonSpec{
			Label:     "GitHub",
			Icon:      titleGitHubIcon,
			Size:      28,
			IconSize:  16,
			Bg:        theme.Faint,
			HoverBg:   theme.Hover,
			PressBg:   theme.Press,
			Ink:       theme.InkMuted,
			Tooltip:   "RedDesk GitHub 主页（右键复制链接）",
			SkipFocus: true,
		})
		if githubBtn.Clicked() {
			m.openExternal(githubURL)
		}
		v.ContextMenu(githubBtn, func(menu *v.MenuItems) {
			if menu.Item("复制链接").Clicked() {
				if v.SetClipboardText(githubURL) == nil {
					m.showToast("已复制链接")
				}
			}
		})

		bm, hasAvatar := m.currentAvatarBitmap()
		avatar := components.Hoverable(
			v.ButtonBase("用户菜单").Size(28, 28).Radius(14).Background(theme.Accent).Tooltip("账号与设置"),
			gfx.RGB(52, 68, 172), gfx.RGB(41, 56, 148),
		).Children(func() {
			if hasAvatar {
				v.Row().Size(28, 28).Draw(func(d *v.DrawContext) {
					d.Canvas.DrawBitmap(bm, d.Rect)
				})
				return
			}
			v.Text(userInitials(m.Username)).Color(theme.White).Bold().FontSize(12)
		})
		if avatar.Clicked() {
			m.userMenu = !m.userMenu
		}
		v.Menu(avatar, &m.userMenu, func(menu *v.MenuItems) {
			menu.Align(v.End)
			label := strings.TrimSpace(m.Username)
			if label == "" {
				label = "当前用户"
			}
			menu.Label(label)
			menu.Separator()
			if menu.Item("设置").Clicked() {
				m.updates.modalOpen = false
				m.updates.settingsOpen = true
				m.updates.settingsTab = "updates"
			}
			menu.Separator()
			if menu.Item("断开连接").Destructive().Clicked() {
				m.Logout("")
			}
		})
	})

	if m.Connected() && quickJumpAnchor.Valid() && m.quickJumpOpen {
		v.Popover(quickJumpAnchor, &m.quickJumpOpen, v.PopoverSpec{
			Align:            v.End,
			Width:            276,
			Padding:          10,
			Offset:           2,
			NoDismiss:        true,
			Instant:          true,
			KeepOpenOnAnchor: true,
			InitialFocusID:   m.quickJumpInputID,
		}, func() {
			doJump := func() {
				var row r.Row
				if id, note, ok := parseQuickJump(m.quickJumpText); ok {
					row = r.Row{ID: id, Note: note}
				} else if c := m.MediaClient(); c != nil {
					raw := strings.TrimSpace(m.quickJumpText)
					candidate := raw
					if target, tok := linkrouter.ParseTargetURL(raw, c.Base()); tok {
						candidate = target
					}
					if parsed, pok := c.ParseLink(candidate); pok {
						row = parsed
					} else if spec, sok := c.ParseIssueListLink(candidate); sok {
						m.quickJumpErr = ""
						m.quickJumpText = ""
						m.quickJumpOpen = false
						m.quickJumpFocusFrames = 0
						m.quickJumpLeaveAt = 0
						m.updates.modalOpen = false
						m.updates.settingsOpen = false
						if m.NewIssue != nil && !m.NewIssue.Submitting {
							m.CloseNewIssue()
						}
						m.navigateToIssueList(spec, raw, true)
						return
					} else {
						m.quickJumpErr = "请输入任务号（如 #12345）或 Redmine 工单/列表/Wiki 链接"
						return
					}
				} else {
					m.quickJumpErr = "请输入任务号，如 12345 或 #12345"
					return
				}
				m.quickJumpErr = ""
				m.quickJumpText = ""
				m.quickJumpOpen = false
				m.quickJumpFocusFrames = 0
				m.quickJumpLeaveAt = 0
				m.updates.modalOpen = false
				m.updates.settingsOpen = false
				if m.NewIssue != nil && !m.NewIssue.Submitting {
					m.CloseNewIssue()
				}
				m.navigateToRow(row, true)
			}
			escapeID := v.ID()
			if canvas := v.Canvas(); canvas != nil && canvas.Clicked(escapeID) {
				m.quickJumpOpen = false
				m.quickJumpDismissed = true
				m.quickJumpFocusFrames = 0
				m.quickJumpLeaveAt = 0
				m.quickJumpErr = ""
				return
			}
			panel := v.Column().FillWidth().Gap(6).Draw(func(d *v.DrawContext) {
				m.quickJumpPanelRect = d.Rect
				d.Canvas.SetEscapeTarget(escapeID)
			})
			panelHovered := panel.StateWithin().Hovered
			panelFocused := panel.StateWithin().Focused
			panel.Children(func() {
				components.Small("快速跳转（点击图标打开搜索）")
				v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
					v.Key("quick-jump-input")
					qf := v.TextField(&m.quickJumpText, "快速跳转", "任务号或 Redmine 链接").Basis(0).Grow(1)
					m.quickJumpInputID = qf.N().ID
					if m.quickJumpFocusFrames > 0 {
						m.quickJumpFocusFrames--
						if !qf.State().Focused {
							qf.RequestFocus()
						}
					}
					if qf.Submitted() {
						doJump()
					}
					if components.Hand(components.LabelButton("跳转", "快速跳转按钮").Primary().Height(30).PadX(10)).Clicked() {
						doJump()
					}
				})
				if m.quickJumpErr != "" {
					v.Text(m.quickJumpErr).FontSize(12).Color(theme.Warn)
				}
			})
			if v.Shortcut(0, "escape") {
				m.quickJumpOpen = false
				m.quickJumpDismissed = true
				m.quickJumpFocusFrames = 0
				m.quickJumpLeaveAt = 0
				m.quickJumpErr = ""
				return
			}
			page := v.CurrentPage()
			canvas := v.Canvas()
			pointerIn := page != nil && page.GetPointerIn()
			onAnchor := pointerIn && pointInRectPad(page.GetPointer(), m.quickJumpAnchorRect, 2)
			inCorridor := onAnchor || panelHovered
			if !inCorridor && pointerIn {
				inCorridor = pointInQuickJumpCorridor(page.GetPointer(), m.quickJumpAnchorRect, m.quickJumpPanelRect)
			}
			var now time.Duration
			if canvas != nil {
				now = canvas.Now()
			}
			if inCorridor || strings.TrimSpace(m.quickJumpText) != "" {
				m.quickJumpLeaveAt = 0
			} else if !panelFocused || !onAnchor {
				var hovered gfx.ID
				if canvas != nil {
					hovered = canvas.Hovered()
				}
				var anchorID gfx.ID
				if m.quickJumpCtrl != nil {
					anchorID = m.quickJumpCtrl.nodeID
				}
				movedToOther := !hovered.IsZero() && hovered != anchorID && !panelHovered
				if !pointerIn || movedToOther {
					m.quickJumpOpen = false
					m.quickJumpFocusFrames = 0
					m.quickJumpLeaveAt = 0
				} else {
					if m.quickJumpLeaveAt == 0 {
						m.quickJumpLeaveAt = now
						if m.quickJumpLeaveAt == 0 {
							m.quickJumpLeaveAt = time.Nanosecond
						}
					}
					const closeDelay = 60 * time.Millisecond
					if elapsed := now - m.quickJumpLeaveAt; elapsed >= closeDelay {
						m.quickJumpOpen = false
						m.quickJumpFocusFrames = 0
						m.quickJumpLeaveAt = 0
					} else if canvas != nil {
						canvas.RequestFrameIn(closeDelay - elapsed)
					}
				}
			}
		})
	}

	if ctxTab := m.findTabByKey(m.tabCtxKey); ctxTab != nil {
		v.MenuAt(&m.tabCtxMenu, m.tabCtxRect, func(menu *v.MenuItems) {
			if !ctxTab.Permanent() {
				pinLabel := "固定标签"
				if ctxTab.Pinned {
					pinLabel = "取消固定"
				}
				if menu.Item(pinLabel).Clicked() {
					m.TogglePin(ctxTab.Key)
				}
				if menu.Item("关闭当前").Clicked() {
					m.closeTab(ctxTab.Key, true)
				}
				menu.Separator()
			}
			if menu.Item("关闭其他未固定").Clicked() {
				m.CloseOtherUnpinned(ctxTab.Key)
				m.pruneViews()
			}
			if menu.Item("关闭右侧未固定").Clicked() {
				m.CloseRightUnpinned(ctxTab.Key)
				m.pruneViews()
			}
			if menu.Item("清理全部未固定").Destructive().Clicked() {
				m.CloseAllUnpinned()
				m.pruneViews()
			}
		})
	}
}

func (m *model) findTabByKey(key string) *workbench.Tab {
	for _, t := range m.Tabs {
		if t.Key == key {
			return t
		}
	}
	return nil
}
