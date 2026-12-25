package ui

import (
	"fmt"
	"strconv"
	"strings"

	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

func (m *model) searchView() {
	m.lastContentKey = workbench.SearchKey
	if m.Connected() && !m.updates.modalOpen && !m.updates.settingsOpen {
		for i := range min(len(m.Presets), 9) {
			if v.Shortcut(v.Primary, strconv.Itoa(i+1)) {
				m.switchToPreset(m.Presets[i].Name)
				break
			}
		}
	}

	v.Column().Fill().PadX(24).PadY(18).Gap(12).Children(func() {
		components.Row(func() {
			searchBox := v.TextField(&m.Query.Text, "搜索", "关键词、#编号、工单/列表或 Wiki 链接").Grow(1)
			if m.focusSearch {
				m.focusSearch = false
				searchBox.RequestFocus()
			}
			submitted := searchBox.Submitted()
			if components.Hand(v.Button("搜索")).Clicked() || submitted {
				m.searchPanel = ""
				m.filterOpens = filterOpens{}
				term := strings.TrimSpace(m.Query.Text)
				if strings.Contains(term, "://") {
					if c := m.MediaClient(); c != nil {
						if spec, ok := c.ParseIssueListLink(term); ok {
							m.Message = ""
							m.navigateToIssueList(spec, term, true)
							return
						}
					}
				}
				m.RunSearch("all", false)
			}
			for _, p := range []string{"筛选", "预设"} {
				if components.Secondary(p) {
					if m.searchPanel == p {
						m.searchPanel = ""
					} else {
						m.searchPanel = p
					}
					m.filterOpens = filterOpens{}
					m.filterSearch = ""
				}
			}
			hasContent := m.SearchRan || strings.TrimSpace(m.Query.Text) != "" || m.Query.HasFilters() || m.Local != ""
			if components.Hand(v.Button("清空").Outline().Disabled(!hasContent)).Clicked() {
				m.ClearSearch()
				m.searchPanel = ""
				m.filterOpens = filterOpens{}
				m.filterSearch = ""
				if m.searchScrollY != nil {
					m.searchScrollY["issues"] = 0
					m.searchScrollY["wiki"] = 0
				}
				if m.pendingSearchY != nil {
					m.pendingSearchY["issues"] = 0
					m.pendingSearchY["wiki"] = 0
				}
			}
		})

		if len(m.Presets) > 0 {
			components.Row(func() {
				components.Small("快捷预设")
				for i, p := range m.Presets {
					v.Key("quick-preset/" + p.Name)
					active := m.ActivePreset == p.Name
					btn := components.LabelButton(p.Name, "切换预设 "+p.Name)
					if i < 9 {
						btn = btn.Tooltip(fmt.Sprintf("%s (Ctrl+%d)", p.Name, i+1))
					}
					if active {
						btn = btn.Primary()
					} else {
						btn = btn.Outline()
					}
					if components.Hand(btn).Clicked() {
						m.switchToPreset(p.Name)
					}
				}
			})
		}

		if m.Message != "" {
			components.Row(func() {
				v.Wrap(m.Message).Grow(1).Color(theme.Accent)
				if components.Hand(v.Button("×").Ghost()).Clicked() {
					m.Message = ""
				}
			})
		}

		switch m.searchPanel {
		case "筛选":
			m.filters()
		case "预设":
			m.saved()
		}

		components.Row(func() {
			if m.SearchRan {
				v.Paragraph(m.summary(m.Applied), 2).Grow(1).FontSize(13).Color(theme.Accent)
			} else {
				v.Text("输入关键词或设置筛选条件后点击“搜索”").Grow(1).FontSize(13).Muted()
			}
			v.TextField(&m.Local, "列表内过滤", "在已载入结果中过滤…").Width(240)
		})

		if m.searchCat != "wiki" {
			m.searchCat = "issues"
		}
		v.Tabs(&m.searchCat, []string{"issues", "wiki"}, func(c string) string {
			if c == "issues" {
				if !m.SearchRan {
					return "问题"
				}
				return fmt.Sprintf("问题  %d", max(m.IssueResults.Total, len(m.IssueResults.Rows)))
			}
			if !m.SearchRan {
				return "Wiki"
			}
			return fmt.Sprintf("Wiki  %d", max(m.WikiResults.Total, len(m.WikiResults.Rows)))
		}).FillWidth()

		if m.searchCat == "wiki" {
			m.searchBucketView("wiki", &m.WikiResults)
		} else {
			m.searchBucketView("issues", &m.IssueResults)
		}
	})
}

func (m *model) searchBucketView(target string, b *workbench.SearchBucket) {
	if b.Err != "" {
		components.Row(func() {
			v.Wrap(b.Err).Grow(1).Color(theme.Warn)
			if components.Secondary("重试") {
				m.RunSearch(target, b.Offset > 0)
			}
		})
	}
	components.Row(func() {
		if b.Busy {
			components.Small("正在向服务器查询…")
		} else if !m.SearchRan {
			components.Small("尚未执行搜索")
		} else {
			components.Small(fmt.Sprintf("已载入 %d 项 · 已查 %d / %d", len(b.Rows), b.Offset, b.Total))
		}
		v.Spacer()
		if m.SearchRan && components.Hand(v.Button("刷新").Ghost().Disabled(b.Busy)).Clicked() {
			m.Query = m.Applied.Clone()
			m.RunSearch(target, false)
		}
	})

	rows := b.FilteredRows(m.Local)
	if m.Local != "" {
		components.Small(fmt.Sprintf("本地匹配 %d / %d", len(rows), len(b.Rows)))
	}

	if m.searchScrollY == nil {
		m.searchScrollY = make(map[string]float32)
	}
	if m.pendingSearchY == nil {
		m.pendingSearchY = make(map[string]float32)
	}
	if len(rows) == 0 {
		v.Key("search-empty/" + target)
		v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12).Gap(8).Children(func() {
			if m.SearchRan && !b.Busy && b.Err == "" {
				if b.More {
					components.Small("本页没有匹配项，继续加载可查看更多")
				} else if target == "wiki" && strings.TrimSpace(m.Applied.Text) == "" && len(m.Applied.Projects) != 1 {
					components.Small("输入 Wiki 关键词，或在筛选中选择单个项目浏览 Wiki 目录")
				} else {
					components.Small("没有匹配的结果")
				}
			}
			if b.More {
				m.nextSearchPage(target, b.Busy)
			}
		})
		return
	}

	listState := &m.issueList
	listVer := &m.issueListVer
	listLocal := &m.issueListLocal
	if target == "wiki" {
		listState = &m.wikiList
		listVer = &m.wikiListVer
		listLocal = &m.wikiListLocal
	}
	if *listVer != b.ListVersion || *listLocal != m.Local {
		*listState = v.ListState{NoTypeahead: true}
		*listVer = b.ListVersion
		*listLocal = m.Local
		if _, hasPending := m.pendingSearchY[target]; !hasPending {
			m.pendingSearchY[target] = 0
			m.searchScrollY[target] = 0
		}
	} else {
		listState.NoTypeahead = true
	}

	layout := measureIssueRowLayout(rows)
	totalItems := len(rows)
	if b.More {
		totalItems++
	}
	v.Key("search-scroll/" + target)
	listBox := v.List(listState, totalItems, func(lr v.ListRow) {
		lr.Element.FillWidth().PadBottom(8)
		if lr.Index < len(rows) {
			m.searchResultRow(rows[lr.Index], layout)
			return
		}
		m.nextSearchPage(target, b.Busy)
	}).Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(12)
	bindScrollOffset(listBox, m.searchScrollY, m.pendingSearchY, target, !b.Busy)
}

func (m *model) searchResultRow(row r.Row, layout issueRowLayout) {
	m.issueRowCard(row, theme.Faint, layout)
}

func (m *model) nextSearchPage(target string, busy bool) {
	if components.Hand(v.Button("加载下一页").Outline().Disabled(busy).FillWidth()).Clicked() {
		m.RunSearch(target, true)
	}
}
