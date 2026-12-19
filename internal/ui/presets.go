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
	m.searchPanel = ""
	m.RunSearch("all", false)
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
		components.Small("保存当前输入与筛选条件，点击“查询”立即执行，或“钉到工作台”作为工作台模块")
		v.Scroll().MaxHeight(240).FillWidth().AlwaysScrollbars().PadRight(10).Gap(8).Children(func() {
			for i, p := range m.Presets {
				v.KeyInt(i + 1)
				v.Column().FillWidth().Background(theme.White).Radius(7).Pad(10).Gap(6).Children(func() {
					components.Row(func() {
						if components.Hand(v.Button(p.Name).Ghost()).Clicked() {
							m.applyPreset(p)
						}
						v.Spacer()
						if components.Hand(v.Button("查询").Label("查询 " + p.Name)).Clicked() {
							m.applyPreset(p)
						}
						pinWidgetID := "preset:" + p.Name
						pinnedToDash := hasWidget(m.Widgets, pinWidgetID)
						pinTxt := "钉到工作台"
						if pinnedToDash {
							pinTxt = "已在工作台"
						}
						if components.Hand(v.Button(pinTxt).Outline().Disabled(pinnedToDash).Label("钉到工作台 " + p.Name)).Clicked() {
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
	})
}
