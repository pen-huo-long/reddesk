package ui

import (
	"slices"
	"strings"

	v "github.com/vivaui/viva/ui"

	"reddesk/internal/store"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

func (m *model) applyPreset(p store.Preset) {
	m.Query = p.Query.Clone()
	m.panel = ""
	m.focus = false
	m.Run(false)
}

func (m *model) saved() {
	components.Title("本地预设")
	v.Paragraph(m.summary(m.Query), 3).Color(theme.Accent).FillWidth()
	components.Row(func() {
		submitted := v.TextField(&m.presetName, "预设名称", "输入新预设名称").Grow(1).Submitted()
		name := strings.TrimSpace(m.presetName)
		action := "保存"
		if m.editing != 0 {
			action = "改名"
		}
		if (v.Button(action).Disabled(name == "").Clicked() || submitted) && name != "" {
			if slices.ContainsFunc(m.Presets, func(p store.Preset) bool { return p.Name == name }) {
				m.Message = "名称已存在，请换一个名称"
			} else if m.editing > 0 {
				items := slices.Clone(m.Presets)
				items[m.editing-1].Name = name
				m.save(items)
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
	components.Small("保存当前输入与筛选条件，点击预设或“查询”即可执行")
	v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(10).Gap(10).Children(func() {
		for i, p := range m.Presets {
			v.KeyInt(i + 1)
			v.Column().FillWidth().Background(theme.White).Radius(7).Pad(10).Gap(6).Children(func() {
				if v.Button(p.Name).Ghost().FillWidth().Clicked() {
					m.applyPreset(p)
				}
				v.Paragraph(m.summary(p.Query), 3).FillWidth().FontSize(13).Muted()
				components.Row(func() {
					if v.Button("查询").Clicked() {
						m.applyPreset(p)
					}
					v.Spacer()
					if components.Secondary("改名") {
						m.editing = i + 1
						m.presetName = p.Name
						m.deleting = 0
					}
					if components.Secondary("删除") {
						m.deleting = i + 1
					}
				})
				if m.deleting == i+1 {
					components.Row(func() {
						if components.Secondary("确认删除") {
							m.save(slices.Delete(slices.Clone(m.Presets), i, i+1))
						}
						if components.Secondary("取消") {
							m.deleting = 0
						}
					})
				}
			})
		}
	})
}
