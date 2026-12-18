package ui

import (
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/buildinfo"
	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

const (
	minSidebarWidth = 320
	minDetailWidth  = 540
)

func (m *model) page() {
	m.updates.init()
	if m.updates.open {
		m.updates.view()
		return
	}
	if m.restore {
		m.restore = false
		m.Model.RestoreSession()
	}
	if m.auto {
		m.auto = false
		m.Login()
	}
	v.Column().Fill().Background(theme.White).Children(func() {
		if !m.Connected() {
			*m = model{Model: m.Model, updates: m.updates, split: v.SplitterState{Pos: 370}}
			m.signIn()
			return
		}
		v.Row().FillWidth().PadX(18).Height(64).Items(v.Center).Gap(14).Children(func() {
			v.Text(buildinfo.Title).FontSize(23).Bold().Color(theme.Accent)
			submitted := v.TextField(&m.Query.Text, "搜索", "关键词、#编号、工单或 Wiki 链接").Grow(1).Submitted()
			v.Checkbox(&m.narrowed, "保留筛选")
			if v.Button("搜索").Clicked() || submitted {
				if !m.narrowed {
					m.Query = r.Query{Text: m.Query.Text, Wiki: m.Query.Wiki}
				}
				m.panel = ""
				m.focus = false
				m.Run(false)
			}
			if components.Secondary("我的待办") {
				m.narrowed = false
				m.Query = r.Query{Mine: true, Status: -1}
				m.panel = ""
				m.focus = false
				m.Run(false)
			}
			components.Small(m.Username + " · 只读")
			if v.Button("关于").Ghost().Clicked() {
				m.updates.open = true
			}
			if v.Button("断开").Ghost().Clicked() {
				m.Logout("")
			}
		})
		if !m.Connected() {
			return
		}
		v.Divider()
		v.Row().Fill().Children(func() {
			if !m.focus {
				// The splitter owns the sidebar width. Long issue titles must wrap
				// within the remaining space instead of shrinking the sidebar.
				v.Column().Width(m.split.Pos).Shrink(0).FillHeight().Background(theme.Faint).Pad(14).Gap(11).Children(m.sidebar)
				v.Splitter(&m.split).Mins(minSidebarWidth, minDetailWidth).Label("调整列表宽度")
			}
			v.Column().Basis(0).Grow(1).FillHeight().PadX(24).PadY(16).Gap(13).Children(m.content)
		})
	})
}

func (m *model) signIn() {
	v.Column().Fill().Items(v.Center).Justify(v.Center).Background(theme.Faint).Children(func() {
		v.Column().Width(460).Pad(32).Radius(14).Gap(16).Background(theme.White).Children(func() {
			v.Text(buildinfo.Title).FontSize(28).Bold().Color(theme.Accent)
			components.Row(func() {
				components.Title("连接 Redmine")
				v.Spacer()
				if v.Button("关于").Ghost().Clicked() {
					m.updates.open = true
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
			if v.Button("连接并查看我的待办").FillWidth().Clicked() || submit {
				m.Login()
			}
			components.Small("只读访问 · 断开时清除已保存的登录信息 · 预设按账号保存在本机")
		})
	})
}
