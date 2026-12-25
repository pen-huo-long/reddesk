package ui

import (
	"time"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/buildinfo"
	"reddesk/internal/linkrouter"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

const messageBannerTimeout = 5 * time.Second

func (m *model) currentPageKey() string {
	switch {
	case m.updates != nil && m.updates.modalOpen:
		return "update-modal"
	case m.updates != nil && m.updates.settingsOpen:
		return "settings"
	case !m.Connected():
		return "signin"
	case m.NewIssue != nil && m.NewIssue.Open:
		return "new-issue"
	case m.IsSearchActive():
		return workbench.SearchKey
	}
	if t := m.ActiveTab(); t != nil {
		return t.Key
	}
	return workbench.DashboardKey
}

func (m *model) syncMessageBanner() {
	if m.Message == "" {
		m.msgLastText = ""
		m.msgShownAt = 0
		m.msgShownPage = ""
		return
	}
	curPage := m.currentPageKey()
	canvas := v.Canvas()
	var now time.Duration
	if canvas != nil {
		now = canvas.Now()
	}
	if m.Message != m.msgLastText {
		m.msgLastText = m.Message
		m.msgShownPage = curPage
		m.msgShownAt = now
		if m.msgShownAt == 0 {
			m.msgShownAt = time.Nanosecond
		}
		if canvas != nil {
			canvas.RequestFrameIn(messageBannerTimeout)
		}
		return
	}
	if curPage != m.msgShownPage {
		m.Message = ""
		m.msgLastText = ""
		m.msgShownAt = 0
		m.msgShownPage = ""
		return
	}
	if canvas != nil && now > 0 {
		elapsed := now - m.msgShownAt
		if elapsed >= messageBannerTimeout {
			m.Message = ""
			m.msgLastText = ""
			m.msgShownAt = 0
			m.msgShownPage = ""
			return
		}
		canvas.RequestFrameIn(messageBannerTimeout - elapsed)
	}
}

func (m *model) page() {
	if canvas := v.Canvas(); canvas != nil && !canvas.ReduceMotion() {
		canvas.SetReduceMotion(true)
	}
	m.updates.init()
	if m.restore {
		m.restore = false
		m.Model.RestoreSession()
	}
	if m.auto {
		m.auto = false
		m.Login()
	}

	if m.Connected() && !m.updates.modalOpen && !m.updates.settingsOpen {
		if v.Shortcut(v.Primary, "w") {
			if !m.IsSearchActive() {
				if t := m.ActiveTab(); t != nil {
					m.closeTab(t.Key, false)
				}
			}
		}
		if v.Shortcut(v.Primary|gfx.ModifierShift, "t") {
			m.ReopenClosed(0)
		}
		if v.Shortcut(v.Primary, "k") {
			m.navigateToSearch()
		}
		if shortcutTriggered(ActionNavBack) {
			m.navigateBack()
		}
		if shortcutTriggered(ActionNavForward) {
			m.navigateForward()
		}
	}

	if m.Connected() {
		m.syncMessageBanner()
		if prev := m.views[m.lastContentKey]; prev != nil && (m.ActiveKey != m.lastContentKey || m.IsSearchActive() || m.NewIssue != nil && m.NewIssue.Open) {
			prev.read.dropVideo()
		}
		if !m.Mock() {
			if c := m.MediaClient(); c != nil {
				if base := c.Base(); base != "" && base != m.lastSyncedRouterBase {
					m.lastSyncedRouterBase = base
					go func() {
						_ = linkrouter.SyncBaseURL(base)
					}()
				}
			}
		}
		if m.pendingExternalURL != "" {
			raw := m.pendingExternalURL
			m.pendingExternalURL = ""
			m.handleExternalURL(raw)
		}
	}
	v.Column().Fill().Background(theme.White).Children(func() {
		m.titlebar()
		v.Divider()
		v.Column().Basis(0).Grow(1).FillWidth().Children(func() {
			if m.updates.modalOpen {
				m.updates.updateModalView()
				return
			}
			if m.updates.settingsOpen {
				m.updates.settingsView(m.gitlabSettingsView, m.linkRouterSettingsView)
				return
			}
			if !m.Connected() {
				m.resetUIOnDisconnect()
				m.signIn()
				return
			}
			if m.NewIssue != nil && m.NewIssue.Open {
				m.newIssueView()
				return
			}
			if m.newPreviewState != nil && m.newPreviewState.read.docs != nil {
				m.releaseTabHeavyState(m.newPreviewState)
			}
			if m.IsSearchActive() {
				m.searchView()
				return
			}
			t := m.ActiveTab()
			if t == nil {
				t = m.OpenDashboard()
			}
			switch t.Kind {
			case workbench.TabDashboard:
				m.lastContentKey = workbench.DashboardKey
				m.dashboardView()
			case workbench.TabIssueList:
				m.lastContentKey = t.Key
				m.issueListView(t)
			default:
				m.contentView(t)
			}
		})
	})
	m.tableModalView()
	m.multiAssigneeModalView()
	m.timeEntryEditModalView()
	m.gitlabListerModalView()
	m.cancelEditConfirmModalView()
}

func (m *model) resetUIOnDisconnect() {
	m.winSaveMu.Lock()
	oldTimer := m.winSaveTimer
	m.winSaveTimer = nil
	m.winSaveMu.Unlock()
	if oldTimer != nil {
		oldTimer.Stop()
	}
	for _, st := range m.views {
		m.releaseTabHeavyState(st)
	}
	m.releaseTabHeavyState(m.newPreviewState)
	if m.mediaCache != nil {
		m.mediaCache.Clear()
	}
	*m = model{
		Model:                 m.Model,
		focusState:            m.focusState,
		updates:               m.updates,
		strip:                 m.strip,
		quickJumpCtrl:         m.quickJumpCtrl,
		grid:                  m.grid,
		darkMode:              m.darkMode,
		gfxTheme:              m.gfxTheme,
		winState:              m.winState,
		persistWindow:         m.persistWindow,
		win:                   m.win,
		restoreOriginActive:   m.restoreOriginActive,
		restoreOriginTarget:   m.restoreOriginTarget,
		restoreOriginAttempts: m.restoreOriginAttempts,
		restoreOriginDeadline: m.restoreOriginDeadline,
		views:                 make(map[string]*tabViewState),
		searchCat:             "issues",
		searchScrollY:         make(map[string]float32),
		pendingSearchY:        make(map[string]float32),
		datePickers:           make(map[string]*datePickerState),
		editorStates:          make(map[string]*editorSyncState),
		editorHeights:         make(map[string]float32),
		widgetLists:           make(map[string]*v.ListState),
		widgetListVers:        make(map[string]uint64),
		pendingExternalURL:    m.pendingExternalURL,
		mediaCache:            newMediaBitmapCache(maxMediaCacheBytes),
		newPreviewState:       &tabViewState{tab: "详情", scrollOffset: make(map[string]float32), openAttachments: make(map[int]bool), jumpToHeadingIdx: -1, highlightHeadingIdx: -1},
	}
}

func (m *model) signIn() {
	v.Column().Fill().Items(v.Center).Justify(v.Center).Background(theme.Faint).Children(func() {
		v.Column().Width(460).Pad(32).Radius(14).Gap(16).Background(theme.White).Children(func() {
			v.Text(buildinfo.Title).FontSize(28).Bold().Color(theme.Accent)
			components.Row(func() {
				components.Title("连接 Redmine")
				v.Spacer()
				if components.Hand(v.Button("设置").Ghost()).Clicked() {
					m.updates.modalOpen = false
					m.updates.settingsOpen = true
					if m.updates.settingsTab == "" {
						m.updates.settingsTab = "updates"
					}
				}
			})
			if m.Connecting {
				v.Text("正在验证账号…")
				if components.Secondary("取消") {
					m.Disconnect("")
				}
				return
			}
			if m.Mock() {
				if components.Secondary("重新连接示例") {
					m.Login()
				}
				return
			}
			v.Text("实例地址")
			v.TextField(&m.Base, "实例地址", "https://example.org/redmine").FillWidth()
			v.Text("个人 API Key")
			submit := v.TextField(&m.Key, "个人 API Key", "请输入 API Key").Secure().FillWidth().Submitted()
			v.Checkbox(&m.Remember, "记住登录信息（系统密钥环）")
			if m.Err != "" {
				v.Wrap(m.Err).FillWidth().Color(theme.Warn)
			}
			if components.Hand(v.Button("连接并打开工作台").FillWidth()).Clicked() || submit {
				m.Login()
			}
			components.Small("支持完整读写协作与 GitLab 集成 · 凭据存系统密钥环，预设按账号保存在本机")
		})
	})
}
