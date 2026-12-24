package ui

import (
	"fmt"
	"strings"

	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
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
					if components.Hand(components.LabelButton("引用", fmt.Sprintf("引用评论 %d", row.id)).Ghost()).Clicked() {
						clearNoteHighlight(state)
						m.QuoteJournal(x.ID, row.user, row.notes)
						state.commentComposerOpen = true
						state.scrollToBottom = 3
					}
				}
			})
			if state.showActivity && row.text != "" {
				v.Wrap(row.text).Muted().FillWidth()
			}
			if row.notes != "" {
				m.rich(state, fmt.Sprintf("评论 %d", row.index), row.notes, rctx, x.Attachments)
			}
		})
		v.Divider()
	}
}
