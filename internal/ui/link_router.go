package ui

import (
	"os"
	"strings"
	"time"

	v "github.com/vivaui/viva/ui"

	"reddesk/internal/linkrouter"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

func (m *model) bringWindowToFront() {
	win := m.win
	if win == nil {
		return
	}
	win.Show()
	fs := m.focusState
	if fs == nil {
		fs = newWindowFocusState()
		m.focusState = fs
	}
	seq := fs.seq.Add(1)
	go func() {
		raised := raiseCurrentProcessWindow()
		pulseTop := func() {
			if win.SetAlwaysOnTop(true) == nil {
				time.Sleep(120 * time.Millisecond)
				if fs.seq.Load() == seq {
					_ = win.SetAlwaysOnTop(false)
				}
			}
			_ = win.RequestAttention()
		}
		if !raised {
			pulseTop()
			return
		}
		time.Sleep(150 * time.Millisecond)
		if fs.seq.Load() == seq && !fs.isForeground() {
			pulseTop()
		}
	}()
}

func (m *model) handleExternalURL(raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	m.bringWindowToFront()
	if m.updates != nil && !m.updates.installing {
		m.updates.modalOpen = false
		m.updates.settingsOpen = false
	}
	if !m.Connected() {
		m.pendingExternalURL = raw
		m.Message = "登录后将自动打开外部链接"
		return
	}
	c := m.MediaClient()
	if c == nil {
		return
	}
	target := raw
	if parsedTarget, ok := linkrouter.ParseTargetURL(raw, c.Base()); ok {
		target = parsedTarget
	}
	row, ok := c.ParseLink(target)
	if !ok {
		if spec, sok := c.ParseIssueListLink(target); sok {
			if m.NewIssue != nil && !m.NewIssue.Submitting {
				m.CloseNewIssue()
			}
			m.navigateToIssueList(spec, raw, true)
			return
		}
		m.Message = "该链接不属于当前 Redmine 实例或暂不支持在应用内打开"
		if !strings.HasPrefix(strings.ToLower(raw), "reddesk://") {
			m.openExternal(raw)
		}
		return
	}
	if m.NewIssue != nil && !m.NewIssue.Submitting {
		m.CloseNewIssue()
	}
	m.navigateToRow(row, true)
}

func (m *model) reloadLinkRouterState() {
	m.lrLoaded = true
	m.lrCfg = linkrouter.Load()
	m.lrBrowsers = linkrouter.ListBrowsers()
	m.lrIsDefault = linkrouter.IsRouterDefault()
	selected := strings.TrimSpace(m.lrCfg.FallbackDesktop)
	valid := false
	for _, b := range m.lrBrowsers {
		if strings.EqualFold(b.DesktopID, selected) {
			selected = b.DesktopID
			valid = true
			break
		}
	}
	if !valid && len(m.lrBrowsers) > 0 {
		selected = m.lrBrowsers[0].DesktopID
	}
	m.lrSelectedDesktop = selected
}

func (m *model) currentRouterBaseURL() string {
	if c := m.MediaClient(); c != nil && !m.Mock() {
		if norm := linkrouter.NormalizeBaseURL(c.Base()); norm != "" {
			return norm
		}
	}
	return m.lrCfg.BaseURL
}

func (m *model) linkRouterSettingsView() {
	if !m.lrLoaded {
		m.reloadLinkRouterState()
	}
	v.Column().FillWidth().Gap(12).PadTop(4).Children(func() {
		if !linkrouter.Supported() {
			v.Wrap("当前平台暂不支持系统级默认浏览器分流。你仍可在顶部「搜索 / 快速跳转」输入框中粘贴 Redmine 工单或 Wiki 链接直接打开。").FillWidth()
			return
		}

		active := m.lrCfg.Enabled && m.lrIsDefault
		statusText := "未启用"
		statusColor := theme.InkMuted
		switch {
		case active:
			statusText = "已启用 · 外部 Redmine 链接将默认使用 RedDesk 打开"
			statusColor = theme.Success
		case m.lrCfg.Enabled && !m.lrIsDefault:
			statusText = "配置已开启，但系统默认浏览器已被其他应用覆盖"
			statusColor = theme.WarnPanelBorder
		}
		components.Row(func() {
			v.Text("接管状态").FontSize(13).Bold().Width(96)
			v.Text(statusText).FontSize(13).Color(statusColor)
		})

		baseURL := m.currentRouterBaseURL()
		components.Row(func() {
			v.Text("匹配实例").FontSize(13).Bold().Width(96)
			if baseURL != "" {
				v.Text(baseURL).FontSize(13).Color(theme.Accent)
			} else {
				v.Text("尚未记录 Redmine 实例地址，请先连接登录").FontSize(13).Color(theme.Warn)
			}
		})

		components.Row(func() {
			v.Text("回退浏览器").FontSize(13).Bold().Width(96)
			if len(m.lrBrowsers) == 0 {
				components.Small("未检测到可用的系统浏览器")
			} else {
				ids := make([]string, len(m.lrBrowsers))
				names := make(map[string]string, len(m.lrBrowsers))
				for i, b := range m.lrBrowsers {
					ids[i] = b.DesktopID
					names[b.DesktopID] = b.Name
				}
				v.Select(&m.lrSelectedDesktop, ids, func(id string) string {
					if n, ok := names[id]; ok {
						return n
					}
					return id
				}).Label("回退浏览器").Width(240)
			}
			if components.Secondary("重新扫描") {
				m.reloadLinkRouterState()
				m.lrMsg = ""
				m.lrErr = ""
			}
		})

		components.Row(func() {
			primaryLabel := "启用外部 Redmine 链接接管"
			if active {
				primaryLabel = "应用更改"
			}
			if components.Hand(v.Button(primaryLabel).Disabled(len(m.lrBrowsers) == 0)).Clicked() {
				m.lrMsg = ""
				m.lrErr = ""
				if m.Mock() {
					m.lrErr = "模拟模式不会修改系统默认浏览器，请在正式版中启用"
				} else if baseURL == "" {
					m.lrErr = "请先连接登录一个 HTTPS Redmine 实例"
				} else {
					cfg := m.lrCfg
					cfg.BaseURL = baseURL
					cfg.FallbackDesktop = m.lrSelectedDesktop
					exe, _ := os.Executable()
					updated, err := linkrouter.Enable(cfg, exe)
					if err != nil {
						m.lrErr = err.Error()
					} else {
						m.lrCfg = updated
						m.lrIsDefault = linkrouter.IsRouterDefault()
						m.lrMsg = "已启用：外部点击当前实例的工单与 Wiki 链接将直接唤醒 RedDesk，其余网页自动转发至 " + updated.FallbackName
					}
				}
			}
			if m.lrCfg.Enabled || m.lrIsDefault {
				if components.Secondary("关闭并恢复默认浏览器") {
					m.lrMsg = ""
					m.lrErr = ""
					if m.Mock() {
						m.lrErr = "模拟模式不会修改系统默认浏览器"
					} else {
						updated, err := linkrouter.Disable(m.lrCfg)
						if err != nil {
							m.lrErr = err.Error()
						} else {
							m.lrCfg = updated
							m.lrIsDefault = linkrouter.IsRouterDefault()
							m.lrMsg = "已关闭分流并恢复系统默认浏览器"
						}
					}
				}
			}
		})

		if m.lrErr != "" {
			v.Wrap(m.lrErr).FillWidth().Color(theme.Warn)
		}
		if m.lrMsg != "" {
			v.Wrap(m.lrMsg).FillWidth().Color(theme.Accent)
		}

		v.Divider()
		v.Wrap("工作原理：启用后会在当前用户目录注册轻量分流器（仅拦截当前 Redmine 实例的 /issues/:id、/issues?...、/projects/:slug/issues?... 和 /projects/:slug/wiki/:page 以及 reddesk:// 链接）。非 Redmine 链接及管理页不会启动主窗口，直接毫秒级转发给所选回退浏览器。随时可在此一键关闭并还原。").FontSize(12).Muted().FillWidth()
		v.Wrap("提示：不启用系统接管时，也可以直接在顶部「搜索 / 快速跳转」输入框中粘贴 Redmine 工单、列表或 Wiki 链接回车打开。").FontSize(12).Muted().FillWidth()
	})
}
