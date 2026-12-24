package ui

import (
	"fmt"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

var relationTypeOrder = []string{
	"relates",
	"duplicates",
	"duplicated",
	"blocks",
	"blocked",
	"precedes",
	"follows",
	"copied_to",
	"copied_from",
}

func relationLabel(kind string) string {
	switch kind {
	case "relates":
		return "关联到"
	case "duplicates":
		return "重复"
	case "duplicated":
		return "与其重复"
	case "blocks":
		return "阻挡"
	case "blocked":
		return "被阻挡"
	case "precedes":
		return "优先于"
	case "follows":
		return "跟随于"
	case "copied_to":
		return "复制到"
	case "copied_from":
		return "复制于"
	default:
		if kind == "" {
			return "关联到"
		}
		return kind
	}
}

func inverseRelationKind(kind string) string {
	switch kind {
	case "duplicates":
		return "duplicated"
	case "duplicated":
		return "duplicates"
	case "blocks":
		return "blocked"
	case "blocked":
		return "blocks"
	case "precedes":
		return "follows"
	case "follows":
		return "precedes"
	case "copied_to":
		return "copied_from"
	case "copied_from":
		return "copied_to"
	default:
		return kind
	}
}

type compactRelItem struct {
	relKind  string
	tracker  string
	id       int
	subject  string
	status   string
	assignee string
	progress int
}

func (m *model) buildCompactRelItem(relKind, tracker string, id int, subject, status, assignee string, progress int) compactRelItem {
	item := compactRelItem{
		relKind:  relKind,
		tracker:  strings.TrimSpace(tracker),
		id:       id,
		subject:  strings.TrimSpace(subject),
		status:   strings.TrimSpace(status),
		assignee: strings.TrimSpace(assignee),
		progress: progress,
	}
	if b, ok := m.IssueRefs[id]; ok {
		if item.tracker == "" {
			item.tracker = b.Tracker
		}
		if item.subject == "" {
			item.subject = b.Subject
		}
		if item.status == "" {
			item.status = b.Status
		}
		if item.assignee == "" {
			item.assignee = b.Assignee
		}
		if item.progress == 0 && b.Progress != 0 {
			item.progress = b.Progress
		}
	}
	if item.subject == "" {
		item.subject = fmt.Sprintf("工单 #%d", id)
	}
	return item
}

type compactRelLayout struct {
	relW, kindW, idW, stateW, ownerW float32
}

func measureCompactRelLayout(items []compactRelItem) compactRelLayout {
	return measureCompactRelLayoutWithCanvas(items, v.Canvas())
}

func measureCompactRelLayoutWithCanvas(items []compactRelItem, canvas *gfx.Canvas) compactRelLayout {
	var maxRel, maxKind, maxID, maxState, maxOwner float32
	for _, it := range items {
		if it.relKind != "" && it.relKind != "子任务" {
			if w := measureStyledWidth(canvas, relationLabel(it.relKind), 11, true); w > maxRel {
				maxRel = w
			}
		}
		if it.tracker != "" {
			if w := measureStyledWidth(canvas, it.tracker, 12, true); w > maxKind {
				maxKind = w
			}
		}
		if it.id > 0 {
			if w := measureStyledWidth(canvas, fmt.Sprintf("#%d", it.id), 13, true); w > maxID {
				maxID = w
			}
		}
		if it.status != "" {
			if w := measureStyledWidth(canvas, it.status, 11, true); w > maxState {
				maxState = w
			}
		}
		if it.assignee != "" {
			if w := measureStyledWidth(canvas, it.assignee, 12, false); w > maxOwner {
				maxOwner = w
			}
		}
	}
	var l compactRelLayout
	if maxRel > 0 {
		l.relW = min(max(maxRel+12, 44), 76)
	}
	if maxKind > 0 {
		l.kindW = min(max(maxKind+6, 28), 84)
	}
	if maxID > 0 {
		l.idW = min(max(maxID+6, 40), 76)
	}
	if maxState > 0 {
		l.stateW = min(max(maxState+14, 48), 92)
	}
	if maxOwner > 0 {
		l.ownerW = min(max(maxOwner+10, 44), 220)
	}
	return l
}

func (m *model) checklistsSection(state *tabViewState, x *r.Issue) {
	total, done := 0, 0
	for _, it := range x.Checklists {
		if it.Section {
			continue
		}
		total++
		if it.Done {
			done++
		}
	}
	if state.relInitIssueID != x.ID {
		state.checklistsOpen = defaultSectionOpen(total)
	}
	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(6).Children(func() {
		components.Row(func() {
			arrow := "▸"
			if state.checklistsOpen {
				arrow = "▾"
			}
			title := fmt.Sprintf("%s 检查列表", arrow)
			if total > 0 {
				title = fmt.Sprintf("%s 检查列表 (%d/%d)", arrow, done, total)
			}
			if components.Hand(components.LabelButton(title, "切换检查列表").Ghost().Height(28).PadX(4)).Clicked() {
				state.checklistsOpen = !state.checklistsOpen
			}
			v.Spacer()
		})
		if !state.checklistsOpen {
			return
		}
		for idx, it := range x.Checklists {
			if it.Section {
				v.Text(it.Subject).FontSize(12).Bold().Color(theme.InkMuted).PadTop(4)
				continue
			}
			v.Key(fmt.Sprintf("cl-%d-%d", it.ID, idx))
			item := it
			btn := components.Hoverable(
				v.ButtonBase(fmt.Sprintf("检查项 %s", item.Subject)).FillWidth().Radius(6).PadX(6).PadY(4),
				theme.Hover, theme.Press,
			).Children(func() {
				v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
					if item.Done {
						v.Text("☑").FontSize(15).Color(theme.Success).Shrink(0)
						v.Wrap(item.Subject).Basis(0).Grow(1).Muted()
					} else {
						v.Text("☐").FontSize(15).Color(theme.InkMuted).Shrink(0)
						v.Wrap(item.Subject).Basis(0).Grow(1)
					}
				})
			})
			if btn.Clicked() && item.ID > 0 {
				clearNoteHighlight(state)
				m.ToggleChecklist(x.ID, item.ID, !item.Done)
			}
		}
	})
}

func defaultSectionOpen(count int) bool {
	return count > 0 && count <= 5
}

func (m *model) relationsSection(state *tabViewState, x *r.Issue) {
	if state.relInitIssueID != x.ID {
		state.relInitIssueID = x.ID
		state.childrenOpen = defaultSectionOpen(len(x.Children))
		state.relationsOpen = defaultSectionOpen(len(x.Relations))
		clTotal := 0
		for _, it := range x.Checklists {
			if !it.Section {
				clTotal++
			}
		}
		state.checklistsOpen = defaultSectionOpen(clTotal)
	}
	var children []compactRelItem
	var rels []compactRelItem
	var layout compactRelLayout
	childCount := len(x.Children)
	relCount := len(x.Relations)
	if state.childrenOpen || state.relationsOpen {
		rk := relCacheKey{
			issueID:     x.ID,
			updated:     x.Updated,
			issueRefVer: m.IssueRefVer,
			childrenLen: childCount,
			relsLen:     relCount,
			hasCanvas:   v.Canvas() != nil,
			valid:       true,
		}
		if state.relKey != rk {
			children = make([]compactRelItem, 0, childCount)
			for _, ch := range x.Children {
				children = append(children, m.buildCompactRelItem("子任务", ch.Tracker.Name, ch.ID, ch.Subject, ch.Status, ch.Assignee, ch.Progress))
			}
			rels = make([]compactRelItem, 0, relCount)
			for _, rel := range x.Relations {
				other := rel.To
				relKind := rel.Kind
				if other == x.ID {
					other = rel.From
					relKind = inverseRelationKind(rel.Kind)
				}
				rels = append(rels, m.buildCompactRelItem(relKind, rel.Tracker, other, rel.Subject, rel.Status, rel.Assignee, rel.Progress))
			}
			all := make([]compactRelItem, 0, len(children)+len(rels))
			all = append(all, children...)
			all = append(all, rels...)
			layout = measureCompactRelLayout(all)
			state.relKey = rk
			state.relChildren = children
			state.relItems = rels
			state.relLayout = layout
		} else {
			children = state.relChildren
			rels = state.relItems
			layout = state.relLayout
		}
	}
	relDraft := m.RelationDraft(x.ID)

	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(6).Children(func() {
		components.Row(func() {
			arrow := "▸"
			if state.childrenOpen {
				arrow = "▾"
			}
			if components.Hand(components.LabelButton(fmt.Sprintf("%s 子任务 (%d)", arrow, childCount), "切换子任务").Ghost().Height(28).PadX(4)).Clicked() {
				state.childrenOpen = !state.childrenOpen
			}
			v.Spacer()
			if detailIconTextAction(titlePlusIcon, "新增", "添加子任务", false).Clicked() {
				m.OpenNewIssue(x)
			}
		})
		if state.childrenOpen {
			if len(children) == 0 {
				components.Small("无子任务")
			} else {
				for _, it := range children {
					m.compactRelatedRow(it, layout, fmt.Sprintf("子任务 #%d", it.id), false)
				}
			}
		}
	})

	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(6).Children(func() {
		components.Row(func() {
			arrow := "▸"
			if state.relationsOpen {
				arrow = "▾"
			}
			if components.Hand(components.LabelButton(fmt.Sprintf("%s 相关的问题 (%d)", arrow, relCount), "切换相关的问题").Ghost().Height(28).PadX(4)).Clicked() {
				state.relationsOpen = !state.relationsOpen
			}
			v.Spacer()
			if detailIconTextAction(titlePlusIcon, "新增", "添加相关问题", relDraft.Open).Clicked() {
				relDraft.Open = !relDraft.Open
				relDraft.Err = ""
				if relDraft.Open {
					state.relationsOpen = true
				}
			}
		})
		if relDraft.Open {
			v.Column().FillWidth().Background(theme.White).Border(1, theme.Border).Radius(7).Pad(10).Gap(6).Children(func() {
				v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
					v.Select(&relDraft.RelationType, relationTypeOrder, relationLabel).Label("关联类型").Width(120)
					v.Text("问题 #").FontSize(13).Muted()
					tf := v.TextField(&relDraft.TargetText, "关联问题编号", "输入工单号，如 8026").Width(180)
					if tf.Submitted() {
						m.SubmitRelation(x.ID)
					}
					addLabel := "新增"
					if relDraft.Submitting {
						addLabel = "提交中…"
					}
					if components.Hand(components.LabelButton(addLabel, "确认添加关联").Primary().Disabled(relDraft.Submitting)).Clicked() {
						m.SubmitRelation(x.ID)
					}
					if components.Hand(components.LabelButton("取消", "取消添加关联").Ghost().Disabled(relDraft.Submitting)).Clicked() {
						relDraft.Open = false
						relDraft.Err = ""
						relDraft.TargetText = ""
					}
				})
				if relDraft.Err != "" {
					v.Text(relDraft.Err).FontSize(12).Color(theme.Warn)
				}
			})
		}
		if state.relationsOpen {
			if len(rels) == 0 {
				components.Small("无相关任务")
			} else {
				for _, it := range rels {
					m.compactRelatedRow(it, layout, fmt.Sprintf("%s #%d", relationLabel(it.relKind), it.id), true)
				}
			}
		}
	})

	if len(x.Changesets) > 0 {
		v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(8).Children(func() {
			components.Title(fmt.Sprintf("关联提交 (%d)", len(x.Changesets)))
			for _, change := range x.Changesets {
				body(change.Revision + "   " + change.Comments)
			}
		})
	}
}

func (m *model) compactRelatedRow(it compactRelItem, layout compactRelLayout, hitLabel string, showRelKind bool) {
	base := v.ButtonBase(hitLabel).FillWidth().Background(theme.White).Radius(6).PadX(10).PadY(6)
	btn := components.HoverCard(base).Children(func() {
		v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
			if showRelKind && layout.relW > 0 {
				v.Row().Width(layout.relW).Shrink(0).Items(v.Center).Justify(v.Center).Background(theme.Blue).Radius(4).PadX(4).PadY(1).Children(func() {
					v.Text(relationLabel(it.relKind)).FontSize(11).Bold().Color(theme.Accent).Ellipsis()
				})
			}
			if layout.kindW > 0 {
				v.Row().Width(layout.kindW).Shrink(0).Items(v.Center).Children(func() {
					if it.tracker != "" {
						_, kfg := trackerBadgeStyle(it.tracker)
						v.Text(it.tracker).FontSize(12).Bold().Color(kfg).Ellipsis()
					}
				})
			}
			if layout.idW > 0 {
				v.Row().Width(layout.idW).Shrink(0).Items(v.Center).Children(func() {
					if it.id > 0 {
						v.Text(fmt.Sprintf("#%d", it.id)).FontSize(13).Bold().Color(theme.Accent)
					}
				})
			}
			v.Text(it.subject).FontSize(13).Bold().Ellipsis().Basis(0).Grow(1)
			if layout.stateW > 0 {
				v.Row().Width(layout.stateW).Shrink(0).Items(v.Center).Justify(v.Center).Children(func() {
					renderStatusBadge(it.status, true)
				})
			}
			if layout.ownerW > 0 {
				v.Row().Width(layout.ownerW).Shrink(0).Items(v.Center).Children(func() {
					if it.assignee != "" {
						v.Text(it.assignee).FontSize(12).Muted().Ellipsis()
					}
				})
			}
			renderProgressBar(it.progress)
		})
	})
	if btn.Clicked() {
		m.navigateToRow(r.Row{ID: it.id, Title: it.subject}, true)
	}
}
