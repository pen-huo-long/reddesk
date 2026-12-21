package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

type multiAssigneeModalState struct {
	open     bool
	title    string
	target   *string
	search   string
	onlySel  bool
	selected map[int]bool
}

func parseSelectedUserIDs(raw string) map[int]bool {
	out := make(map[int]bool)
	s := strings.NewReplacer("、", ",", "，", ",", "\n", ",").Replace(raw)
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if id, err := strconv.Atoi(part); err == nil && id > 0 {
			out[id] = true
		}
	}
	return out
}

func formatSelectedUserIDs(sel map[int]bool) string {
	var ids []int
	for id, on := range sel {
		if on && id > 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, ", ")
}

func (m *model) openMultiAssigneeModal(title string, target *string) {
	if target == nil {
		return
	}
	m.multiAssigneeModal = multiAssigneeModalState{
		open:     true,
		title:    title,
		target:   target,
		selected: parseSelectedUserIDs(*target),
	}
}

func (m *model) multiAssigneeModalView() {
	st := &m.multiAssigneeModal
	if st.selected == nil {
		st.selected = make(map[int]bool)
	}
	vp := v.PageBounds()
	modalW := min(float32(760), max(vp.Width-48, 420))
	v.Modal(&st.open, st.title, v.ModalSpec{Width: modalW, Description: "支持关键字过滤与多选"}, func() {
		if !st.open {
			return
		}
		type memberItem struct {
			id    int
			name  string
			label string
		}
		var all []memberItem
		seen := make(map[int]bool)
		if m.UserID > 0 {
			meName := strings.TrimSpace(m.Username)
			lbl := "<< 我 >>"
			if meName != "" {
				lbl = fmt.Sprintf("<< 我 >> (%s)", meName)
			}
			all = append(all, memberItem{id: m.UserID, name: meName + " << 我 >>", label: lbl})
			seen[m.UserID] = true
		}
		for _, mem := range m.ProjectCatalog.Members {
			if mem.ID <= 0 || seen[mem.ID] {
				continue
			}
			seen[mem.ID] = true
			name := strings.TrimSpace(mem.Name)
			if name == "" {
				name = m.resolveAssigneeName(mem.ID, "")
			}
			all = append(all, memberItem{id: mem.ID, name: name, label: name})
		}
		// 保留已选但不在项目成员列表中的用户，避免打开弹框时丢失
		var extraIDs []int
		for id, on := range st.selected {
			if on && id > 0 && !seen[id] {
				extraIDs = append(extraIDs, id)
			}
		}
		slices.Sort(extraIDs)
		for _, id := range extraIDs {
			name := m.resolveAssigneeName(id, "")
			all = append(all, memberItem{id: id, name: name, label: name})
		}

		v.Column().FillWidth().Gap(10).Children(func() {
			components.Row(func() {
				v.TextField(&st.search, "筛选成员", "输入姓名关键字过滤…").Basis(0).Grow(1)
				if components.Hand(components.LabelButton(func() string {
					if st.onlySel {
						return "显示全部"
					}
					return fmt.Sprintf("仅看已选 (%d)", len(st.selected))
				}(), "切换仅看已选").Outline()).Clicked() {
					st.onlySel = !st.onlySel
				}
				if components.Hand(components.LabelButton("清空已选", "清空多人指派").Ghost()).Clicked() {
					clear(st.selected)
				}
			})

			term := strings.ToLower(strings.TrimSpace(st.search))
			filtered := make([]memberItem, 0, len(all))
			for _, it := range all {
				if st.onlySel && !st.selected[it.id] {
					continue
				}
				if term != "" && !strings.Contains(strings.ToLower(it.label), term) && !strings.Contains(strings.ToLower(it.name), term) {
					continue
				}
				filtered = append(filtered, it)
			}

			const cols = 4
			v.Scroll().MaxHeight(380).FillWidth().AlwaysScrollbars().PadRight(8).Gap(6).Children(func() {
				if len(filtered) == 0 {
					components.Small("未找到匹配成员")
					return
				}
				for i := 0; i < len(filtered); i += cols {
					v.Row().FillWidth().Gap(8).Children(func() {
						for j := range cols {
							idx := i + j
							v.Row().Basis(0).Grow(1).Items(v.Center).Children(func() {
								if idx >= len(filtered) {
									return
								}
								it := filtered[idx]
								v.KeyInt(it.id)
								checked := st.selected[it.id]
								bg := theme.White
								border := theme.Border
								mark := "☐"
								markColor := theme.InkMuted
								if checked {
									bg = theme.Blue
									border = theme.Accent
									mark = "☑"
									markColor = theme.Accent
								}
								cell := components.Hoverable(
									v.ButtonBase(it.label).FillWidth().Background(bg).Border(1, border).Radius(6).PadX(8).PadY(5),
									theme.Blue, theme.BlueHover,
								).Children(func() {
									v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
										v.Text(mark).FontSize(14).Color(markColor).Shrink(0)
										txt := v.Text(it.label).FontSize(13).Ellipsis().Basis(0).Grow(1)
										if checked {
											txt.Color(theme.Accent).Bold()
										}
									})
								})
								if cell.Clicked() {
									if checked {
										delete(st.selected, it.id)
									} else {
										st.selected[it.id] = true
									}
								}
							})
						}
					})
				}
			})
		})
	}, func() {
		components.Small(fmt.Sprintf("已选择 %d 人", len(st.selected)))
		v.Spacer()
		if components.Hand(components.LabelButton("取消", "取消多人选择").Outline()).Clicked() {
			st.open = false
		}
		if components.Hand(components.LabelButton("确定", "确认多人选择").Primary()).Clicked() {
			if st.target != nil {
				*st.target = formatSelectedUserIDs(st.selected)
			}
			st.open = false
		}
	})
}
