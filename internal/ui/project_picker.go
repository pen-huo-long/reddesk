package ui

import (
	"slices"
	"strings"

	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

type projectTreeNode struct {
	ref      r.Ref
	children []*projectTreeNode
}

func buildProjectTree(projects []r.Ref) []*projectTreeNode {
	if len(projects) == 0 {
		return nil
	}
	byID := make(map[int]*projectTreeNode, len(projects))
	order := make([]*projectTreeNode, 0, len(projects))
	for _, p := range projects {
		if p.ID <= 0 {
			continue
		}
		node := &projectTreeNode{ref: p}
		byID[p.ID] = node
		order = append(order, node)
	}
	var roots []*projectTreeNode
	for _, node := range order {
		pid := 0
		if node.ref.Parent != nil {
			pid = node.ref.Parent.ID
		}
		if parent, ok := byID[pid]; ok && pid != node.ref.ID {
			parent.children = append(parent.children, node)
		} else {
			roots = append(roots, node)
		}
	}
	return roots
}

func projectTreeMatches(node *projectTreeNode, term string) bool {
	if term == "" {
		return true
	}
	if strings.Contains(strings.ToLower(node.ref.Name), term) || strings.Contains(strings.ToLower(node.ref.Identifier), term) {
		return true
	}
	for _, ch := range node.children {
		if projectTreeMatches(ch, term) {
			return true
		}
	}
	return false
}

func (m *model) projectPicker(label string, open *bool, search *string, expanded map[int]bool, selectedID int, projects []r.Ref, disabled bool, onChange func(int)) {
	curName := "选择项目"
	for _, p := range projects {
		if p.ID == selectedID && strings.TrimSpace(p.Name) != "" {
			curName = p.Name
			break
		}
	}
	var anchor v.Box
	anchor = components.Hoverable(
		v.ButtonBase(label).FillWidth().Disabled(disabled).Background(theme.White).Border(1, theme.Border).Radius(6).PadX(10).PadY(6),
		theme.Hover, theme.Press,
	).Children(func() {
		v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
			v.Text(curName).Ellipsis().Basis(0).Grow(1)
			v.Text("▾").Muted().FontSize(12)
		})
	})
	if anchor.Clicked() && !disabled {
		*open = !*open
		*search = ""
	}
	v.Popover(anchor, open, v.PopoverSpec{MatchAnchorWidth: true, Width: 340, Align: v.Start, Instant: true}, func() {
		v.TextField(search, label+"过滤", "输入项目名称过滤…").FillWidth()
		term := strings.ToLower(strings.TrimSpace(*search))
		roots := buildProjectTree(projects)

		v.Scroll().MaxHeight(340).FillWidth().AlwaysScrollbars().PadRight(8).Gap(2).Children(func() {
			if len(roots) == 0 {
				components.Small("无可选项目")
				return
			}
			shown := 0
			var renderNode func(node *projectTreeNode, depth int)
			renderNode = func(node *projectTreeNode, depth int) {
				if term != "" && !projectTreeMatches(node, term) {
					return
				}
				shown++
				v.KeyInt(node.ref.ID)
				hasChildren := len(node.children) > 0
				isExpanded := expanded[node.ref.ID]
				if term != "" && hasChildren {
					// 搜索时自动展开包含匹配项的父项目
					for _, ch := range node.children {
						if projectTreeMatches(ch, term) {
							isExpanded = true
							break
						}
					}
				}
				selected := node.ref.ID == selectedID
				bg := theme.White
				if selected {
					bg = theme.Blue
				}
				padLeft := float32(6 + depth*18)
				v.Row().FillWidth().Items(v.Center).Gap(2).PadLeft(padLeft).Children(func() {
					if hasChildren {
						arrow := "▸"
						tLabel := "展开 " + node.ref.Name
						if isExpanded {
							arrow = "▾"
							tLabel = "收起 " + node.ref.Name
						}
						toggle := components.Hoverable(
							v.ButtonBase(tLabel).Width(22).Height(26).Radius(4),
							theme.Hover, theme.Press,
						).Children(func() {
							v.Row().Fill().Items(v.Center).Justify(v.Center).Children(func() {
								v.Text(arrow).FontSize(12).Color(theme.InkMuted)
							})
						})
						if toggle.Clicked() {
							expanded[node.ref.ID] = !expanded[node.ref.ID]
						}
					} else {
						v.Row().Width(22).Shrink(0)
					}
					itemBtn := components.Hoverable(
						v.ButtonBase("项目 "+node.ref.Name).Basis(0).Grow(1).PadX(8).PadY(5).Radius(6).Background(bg),
						theme.Blue, theme.BlueHover,
					).Children(func() {
						v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
							txt := v.Text(node.ref.Name).FontSize(13).Ellipsis().Basis(0).Grow(1)
							if selected {
								txt.Bold().Color(theme.Accent)
							} else if depth == 0 && hasChildren {
								txt.Bold()
							}
							if hasChildren && depth == 0 {
								v.Text(itoaSmall(len(node.children))).FontSize(11).Muted()
							}
						})
					})
					if itemBtn.Clicked() {
						if onChange != nil {
							onChange(node.ref.ID)
						}
						*open = false
					}
				})
				if hasChildren && isExpanded {
					for _, ch := range node.children {
						renderNode(ch, depth+1)
					}
				}
			}
			for _, root := range roots {
				renderNode(root, 0)
			}
			if shown == 0 {
				components.Small("未找到匹配项目")
			}
		})
	})
}

func itoaSmall(n int) string {
	if n <= 0 {
		return ""
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func containsProjectID(projects []r.Ref, id int) bool {
	return slices.ContainsFunc(projects, func(p r.Ref) bool { return p.ID == id })
}
