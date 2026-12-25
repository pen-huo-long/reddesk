package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

func (m *model) historyList(scroll v.Box, state *tabViewState, x *r.Issue, rctx richContext) historyFrame {
	key := historyCacheKey{
		issueID:      x.ID,
		journalCount: len(x.Journals),
		updated:      x.Updated,
		showActivity: state.showActivity,
		notes:        state.notes,
		userVer:      m.UserVer,
		valid:        true,
	}
	if state.historyKey != key {
		needle := strings.ToLower(state.notes)
		rows := make([]cachedJournalRow, 0, len(x.Journals))
		for i := 0; i < len(x.Journals); i++ {
			noteNum := i + 1
			j := x.Journals[i]
			hasNote := strings.TrimSpace(j.Notes) != ""
			if !state.showActivity && !hasNote {
				continue
			}
			var changes []string
			if state.showActivity && len(j.Details) > 0 {
				changes = make([]string, 0, len(j.Details))
				for _, d := range j.Details {
					changes = append(changes, m.formatJournalDetail(x, d.Property, d.Name, d.Old, d.New))
				}
			}
			text := strings.Join(changes, "\n")
			if needle != "" {
				haystack := j.User.Name + " " + j.Notes
				if state.showActivity {
					haystack += " " + text
				}
				if !strings.Contains(strings.ToLower(haystack), needle) {
					continue
				}
			}
			label := fmt.Sprintf("#note-%d  ·  %s   ·   %s", noteNum, j.User.Name, date(j.Created))
			if j.Private {
				label += "   ·   私有备注"
			}
			rows = append(rows, cachedJournalRow{
				index:   i,
				noteNum: noteNum,
				id:      j.ID,
				hasNote: hasNote,
				user:    j.User.Name,
				notes:   j.Notes,
				label:   label,
				text:    text,
			})
		}
		state.historyKey = key
		state.historyRows = rows
		state.historyLayout = historyLayout{}
	}
	rows := state.historyRows
	// Keep the draft reachable when a filter or refresh removes its source row.
	if tab := m.ActiveTab(); tab != nil && tab.JournalEdit != nil {
		id := tab.JournalEdit.Original.JournalID
		if !slices.ContainsFunc(rows, func(row cachedJournalRow) bool { return row.id == id && row.hasNote }) {
			components.Small("原评论不在当前列表中")
			m.journalEditor(tab, state, rctx)
		}
	}
	if len(rows) > historyWindowThreshold {
		return m.windowHistory(scroll, state, x, rctx)
	}
	m.historyRows(scroll, state, x, rctx, rows)
	if len(rows) == 0 {
		if state.showActivity {
			components.Small("没有匹配的动态记录")
		} else {
			components.Small("暂无评论（可勾选“展开动态”查看变更记录）")
		}
	}
	return historyFrame{}
}

func (m *model) historyRows(scroll v.Box, state *tabViewState, x *r.Issue, rctx richContext, rows []cachedJournalRow) {
	tab := m.ActiveTab()
	for _, row := range rows {
		card := v.Column().FillWidth().Gap(6)
		if state.highlightNote == row.noteNum {
			card = card.Background(theme.Blue).Border(1, theme.Accent).Radius(7).PadX(10).PadY(8)
		} else {
			card = card.PadY(2)
		}
		if state.targetNote == row.noteNum {
			card.Draw(func(d *v.DrawContext) {
				state.noteTopY = d.Rect.Y
				if cur := scroll.ScrollState(); cur != nil && state.scrollTopY > 0 {
					state.noteOffset = cur.Offset + (d.Rect.Y - state.scrollTopY)
				}
			})
		}
		card.Children(func() {
			components.Row(func() {
				v.Wrap(row.label).Bold().Color(theme.Accent).Basis(0).Grow(1)
				if row.hasNote {
					if detailIconActionTip(detailLinkIcon, fmt.Sprintf("复制评论链接 %d", row.id), "复制链接", false).Clicked() {
						m.copyDetailLink(fmt.Sprintf("note-%d", row.noteNum))
					}
					if detailIconActionTip(quoteIcon, fmt.Sprintf("引用评论 %d", row.id), "引用", false).Clicked() {
						clearNoteHighlight(state)
						m.QuoteJournal(x.ID, row.user, row.notes)
						state.commentComposerOpen = true
						state.scrollToBottom = 3
					}
					if m.UserID > 0 && x.Journals[row.index].User.ID == m.UserID && row.id > 0 {
						if detailIconActionTip(detailEditIcon, fmt.Sprintf("编辑评论 %d", row.id), "编辑", tab.JournalEdit != nil).Clicked() {
							m.BeginJournalEdit(tab, row.index, false)
						}
						if detailIconActionTip(trashIcon, fmt.Sprintf("删除评论 %d", row.id), "删除", tab.JournalEdit != nil).Clicked() {
							m.BeginJournalEdit(tab, row.index, true)
						}
					}
				}
			})
			if state.showActivity && row.text != "" {
				v.Wrap(row.text).Muted().FillWidth()
			}
			editing := row.hasNote && tab.JournalEdit != nil && tab.JournalEdit.Original.JournalID == row.id
			if editing {
				m.journalEditor(tab, state, rctx)
			}
			if row.notes != "" && (!editing || tab.JournalEdit == nil || tab.JournalEdit.Delete) {
				m.richWithHeadings(state, fmt.Sprintf("评论 %d", row.index), row.notes, rctx, x.Attachments, rctx.onHeading)
			}
		})
		v.Divider()
	}
}

var (
	quoteIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Join: gfx.JoinRound, Cap: gfx.CapRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(4, 6), gfx.LineTo(10, 6), gfx.LineTo(10, 13), gfx.LineTo(6, 18), gfx.MoveTo(10, 12), gfx.LineTo(4, 12), gfx.LineTo(4, 6),
		gfx.MoveTo(14, 6), gfx.LineTo(20, 6), gfx.LineTo(20, 13), gfx.LineTo(16, 18), gfx.MoveTo(20, 12), gfx.LineTo(14, 12), gfx.LineTo(14, 6),
	}}
	trashIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Join: gfx.JoinRound, Cap: gfx.CapRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(3, 6), gfx.LineTo(21, 6), gfx.MoveTo(9, 6), gfx.LineTo(9, 3), gfx.LineTo(15, 3), gfx.LineTo(15, 6),
		gfx.MoveTo(5, 6), gfx.LineTo(6, 21), gfx.LineTo(18, 21), gfx.LineTo(19, 6),
		gfx.MoveTo(10, 10), gfx.LineTo(10, 17), gfx.MoveTo(14, 10), gfx.LineTo(14, 17),
	}}
)

func (m *model) journalEditor(tab *workbench.Tab, state *tabViewState, ctx richContext) {
	d := tab.JournalEdit
	label := "保存评论"
	if d.Delete {
		label = "确认删除评论"
		v.Wrap("删除后无法恢复评论正文。工单字段的变更记录会保留。").Color(theme.Warn).FillWidth()
	} else if d.Submitting {
		components.Small("正在保存评论…")
	} else {
		m.richEditor(richEditorConfig{
			ID: "修改评论", FieldLabel: "修改评论内容",
			Text: &d.Notes, Mode: &d.Mode, Height: 116,
			State: state, Ctx: ctx, Attachments: tab.Issue.Attachments,
		})
	}
	if d.Err != "" {
		v.Wrap(d.Err).Color(theme.Warn).FillWidth()
	}
	components.Row(func() {
		v.Spacer()
		if components.Hand(components.LabelButton("取消", "取消修改评论").Outline().Disabled(d.Submitting)).Clicked() {
			tab.JournalEdit = nil
		}
		disabled := d.Submitting || d.Stale || (!d.Delete && (strings.TrimSpace(d.Notes) == "" || d.Notes == d.Original.Notes))
		if components.Hand(v.Button(label).Primary().Disabled(disabled)).Clicked() {
			m.SubmitJournalEdit(tab)
		}
	})
}
