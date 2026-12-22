package ui

import (
	"fmt"
	"strings"

	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

func (m *model) resolveAssigneeName(id int, knownName string) string {
	if id == 0 {
		return "未指派"
	}
	if id > 0 && id == m.UserID && strings.TrimSpace(m.Username) != "" {
		return m.Username
	}
	if m.Users != nil {
		if name := strings.TrimSpace(m.Users[id]); name != "" {
			return name
		}
	}
	for _, member := range m.ProjectCatalog.Members {
		if member.ID == id && strings.TrimSpace(member.Name) != "" {
			return member.Name
		}
	}
	if strings.TrimSpace(knownName) != "" {
		return knownName
	}
	return fmt.Sprintf("#%d", id)
}

func (m *model) assigneePicker(id string, open *bool, search *string, val *int, knownName string, disabled bool) {
	display := m.resolveAssigneeName(*val, knownName)
	var trigger v.Box
	components.Row(func() {
		trigger = components.Hoverable(
			v.ButtonBase("选择指派给 "+id).Basis(0).Grow(1).Background(theme.White).Border(1, theme.Border).Radius(6).PadX(10).PadY(6).Disabled(disabled),
			theme.Hover, theme.Press,
		).Children(func() {
			v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
				v.Text(display).Ellipsis().Basis(0).Grow(1)
				v.Text("▾").Muted().Shrink(0)
			})
		})
		if m.UserID > 0 {
			if components.Hand(components.LabelButton("指派给我", "指派给我 "+id).Outline().Disabled(disabled)).Clicked() {
				*val = m.UserID
				*open = false
			}
		}
	})
	if trigger.Clicked() {
		*open = !*open
	}
	v.Popover(trigger, open, v.PopoverSpec{Align: v.Start, Instant: true}, func() {
		v.Column().Width(280).Background(theme.White).Border(1, theme.Border).Radius(8).Pad(8).Gap(6).Children(func() {
			v.TextField(search, "搜索指派人", "输入姓名关键字筛选…").FillWidth()
			term := strings.ToLower(strings.TrimSpace(*search))
			v.Scroll().MaxHeight(240).FillWidth().AlwaysScrollbars().Gap(2).Children(func() {
				// 第 1 项固定为 << 我 >>
				if m.UserID > 0 {
					meLabel := "<< 我 >>"
					if strings.TrimSpace(m.Username) != "" {
						meLabel = fmt.Sprintf("<< 我 >> (%s)", m.Username)
					}
					if term == "" || strings.Contains("<< 我 >>", term) || strings.Contains(strings.ToLower(meLabel), term) {
						meBtn := components.LabelButton(meLabel, "<< 我 >>").FillWidth()
						if *val == m.UserID {
							meBtn = meBtn.Primary()
						} else {
							meBtn = meBtn.Ghost()
						}
						if components.Hand(meBtn).Clicked() {
							*val = m.UserID
							*open = false
							*search = ""
						}
					}
				}
				// 第 2 项：未指派
				if term == "" || strings.Contains("未指派", term) {
					noneBtn := components.LabelButton("未指派", "指派给 未指派").FillWidth()
					if *val == 0 {
						noneBtn = noneBtn.Primary()
					} else {
						noneBtn = noneBtn.Ghost()
					}
					if components.Hand(noneBtn).Clicked() {
						*val = 0
						*open = false
						*search = ""
					}
				}
				shown := 0
				for _, member := range m.ProjectCatalog.Members {
					if member.ID <= 0 || member.ID == m.UserID {
						continue
					}
					if term != "" && !strings.Contains(strings.ToLower(member.Name), term) {
						continue
					}
					shown++
					btn := components.LabelButton(member.Name, "指派给 "+member.Name).FillWidth()
					if *val == member.ID {
						btn = btn.Primary()
					} else {
						btn = btn.Ghost()
					}
					if components.Hand(btn).Clicked() {
						*val = member.ID
						*open = false
						*search = ""
					}
				}
				if term != "" && shown == 0 && !(m.UserID > 0 && (strings.Contains("<< 我 >>", term) || strings.Contains(strings.ToLower(m.Username), term))) {
					components.Small("未找到匹配成员")
				}
			})
		})
	})
}
