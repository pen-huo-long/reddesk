package ui

import (
	"slices"
	"strings"

	v "github.com/vivaui/viva/ui"

	"reddesk/internal/store"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

func (m *model) switchToPreset(name string) {
	m.searchPanel = ""
	m.filterOpens = filterOpens{}
	cat := m.searchCat
	if cat != "wiki" {
		cat = "issues"
	}
	if m.pendingSearchY == nil {
		m.pendingSearchY = make(map[string]float32)
	}
	if m.searchScrollY == nil {
		m.searchScrollY = make(map[string]float32)
	}
	snap, hit := m.SwitchPreset(name, cat, m.searchScrollY["issues"], m.searchScrollY["wiki"])
	if hit {
		if snap.Category == "wiki" {
			m.searchCat = "wiki"
		} else {
			m.searchCat = "issues"
		}
		m.pendingSearchY["issues"] = snap.IssueScrollY
		m.pendingSearchY["wiki"] = snap.WikiScrollY
	} else {
		m.searchScrollY["issues"] = 0
		m.searchScrollY["wiki"] = 0
		m.pendingSearchY["issues"] = 0
		m.pendingSearchY["wiki"] = 0
	}
}

func (m *model) applyPreset(p store.Preset) {
	m.switchToPreset(p.Name)
}

func (m *model) saved() {
	v.Column().FillWidth().Background(theme.Faint).Radius(10).Pad(14).Gap(10).Children(func() {
		components.Title("本地预设")
		v.Paragraph(m.summary(m.Query), 2).Color(theme.Accent).FillWidth()
		components.Row(func() {
			submitted := v.TextField(&m.presetName, "预设名称", "输入新预设名称").Grow(1).Submitted()
			name := strings.TrimSpace(m.presetName)
			action := "保存"
			if m.editing != 0 {
				action = "改名"
			}
			if (components.Hand(v.Button(action).Disabled(name == "")).Clicked() || submitted) && name != "" {
				if m.editing > 0 {
					if m.RenamePreset(m.editing-1, name) {
						m.presetName = ""
						m.editing, m.deleting = 0, 0
					}
				} else if slices.ContainsFunc(m.Presets, func(p store.Preset) bool { return p.Name == name }) {
					m.Message = "名称已存在，请换一个名称"
				} else {
					m.save(append(slices.Clone(m.Presets), store.Preset{Name: name, Query: m.Query.Clone()}))
				}
			}
		})
		if m.editing > 0 {
			if components.Secondary("取消改名") {
				m.presetName = ""
				m.editing = 0
			}
		}
		components.Small("保存当前输入与筛选条件，点击“查询”立即执行，或“钉到工作台”作为工作台模块；支持排序、复制及 Ctrl+1～9 快捷切换")
		v.Scroll().MaxHeight(240).FillWidth().AlwaysScrollbars().PadRight(10).Gap(8).Children(func() {
			for i, p := range m.Presets {
				v.KeyInt(i + 1)
				v.Column().FillWidth().Background(theme.White).Radius(7).Pad(10).Gap(6).Children(func() {
					components.Row(func() {
						if components.Hand(v.Button(p.Name).Ghost()).Clicked() {
							m.applyPreset(p)
						}
						v.Spacer()
						if components.Hand(components.LabelButton("查询", "查询 "+p.Name)).Clicked() {
							m.applyPreset(p)
						}
						pinWidgetID := "preset:" + p.Name
						pinnedToDash := hasWidget(m.Widgets, pinWidgetID)
						pinTxt := "钉到工作台"
						if pinnedToDash {
							pinTxt = "已在工作台"
						}
						if components.Hand(components.LabelButton(pinTxt, "钉到工作台 "+p.Name).Outline().Disabled(pinnedToDash)).Clicked() {
							if m.AddWidget(store.Widget{
								ID:     pinWidgetID,
								Kind:   store.WidgetPreset,
								Title:  "预设：" + p.Name,
								Preset: p.Name,
								Limit:  10,
							}) {
								m.Message = "已添加到工作台：" + p.Name
							}
						}
						if components.Hand(components.LabelButton("上移", "上移 "+p.Name).Outline().Disabled(i == 0)).Clicked() {
							m.MovePreset(i, -1)
						}
						if components.Hand(components.LabelButton("下移", "下移 "+p.Name).Outline().Disabled(i == len(m.Presets)-1)).Clicked() {
							m.MovePreset(i, 1)
						}
						if components.Hand(components.LabelButton("复制", "复制 "+p.Name).Outline()).Clicked() {
							if dup, ok := m.DuplicatePreset(i); ok {
								m.Message = "已复制预设：" + dup.Name
							}
						}
						if components.Secondary("改名") {
							m.editing = i + 1
							m.presetName = p.Name
							m.deleting = 0
						}
						if components.Secondary("删除") {
							m.deleting = i + 1
						}
					})
					v.Paragraph(m.summary(p.Query), 2).FillWidth().FontSize(13).Muted()
					if m.deleting == i+1 {
						components.Row(func() {
							if components.Secondary("确认删除") {
								if m.DeletePreset(i) {
									m.deleting = 0
									m.editing = 0
								}
							}
							if components.Secondary("取消") {
								m.deleting = 0
							}
						})
					}
				})
			}
			if len(m.Presets) == 0 {
				components.Small("还没有已保存预设")
			}
		})
	})
}
