package ui

import (
	"slices"
	"strings"

	v "github.com/vivaui/viva/ui"

	"reddesk/internal/store"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

func (m *model) saved() {
	components.Title("本地预设")
	v.Paragraph(m.summary(m.Query), 3).Color(theme.Accent).FillWidth()
	components.Row(func() {
		v.TextField(&m.presetName, "预设名称", "输入新预设名称").Grow(1)
		name := strings.TrimSpace(m.presetName)
		action := "保存"
		if m.editing != 0 {
			action = "改名"
		}
		if v.Button(action).Disabled(name == "").Clicked() {
			if slices.ContainsFunc(m.Presets, func(p store.Preset) bool { return p.Name == name }) {
				m.Message = "名称已存在，请换一个名称"
			} else if m.editing > 0 {
				items := slices.Clone(m.Presets)
				items[m.editing-1].Name = name
				m.save(items)
			} else {
				m.save(append(slices.Clone(m.Presets), store.Preset{Name: name, Query: m.Query}))
			}
		}
	})
	if m.editing > 0 {
		if components.Secondary("取消改名") {
			m.presetName = ""
			m.editing = 0
		}
	}
	components.Small("保存当前输入与筛选条件，点击名称重新查询")
	v.Scroll().Fill().Gap(10).Children(func() {
		for i, p := range m.Presets {
			v.KeyInt(i + 1)
			v.Column().FillWidth().Background(theme.White).Radius(7).Pad(10).Gap(6).Children(func() {
				components.Row(func() {
					if v.Button(p.Name).Ghost().Grow(1).Clicked() {
						m.narrowed = true
						m.Query = p.Query
						m.panel = ""
						m.Run(false)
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
				v.Paragraph(m.summary(p.Query), 3).FillWidth().FontSize(13).Muted()
			})
		}
	})
}
