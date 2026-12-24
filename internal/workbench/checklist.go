package workbench

import (
	"errors"
	"fmt"

	r "reddesk/internal/redmine"
)

func (m *Model) ToggleChecklist(issueID, itemID int, done bool) {
	c := m.client
	if c == nil || issueID <= 0 || itemID <= 0 {
		return
	}
	if m.checklistBusy == nil {
		m.checklistBusy = make(map[int]bool)
	}
	if m.checklistBusy[itemID] {
		return
	}
	tab := m.findTab(fmt.Sprintf("issue:%d", issueID))
	if tab == nil {
		return
	}
	detailSeq := tab.detail.seq
	prevIdx := -1
	prevDone := false
	subject := ""
	for i := range tab.Issue.Checklists {
		if tab.Issue.Checklists[i].ID == itemID {
			prevIdx = i
			prevDone = tab.Issue.Checklists[i].Done
			subject = tab.Issue.Checklists[i].Subject
			tab.Issue.Checklists[i].Done = done
			break
		}
	}
	if prevIdx < 0 {
		return
	}
	m.checklistBusy[itemID] = true
	ctx := m.ctx
	post := m.post
	go func() {
		err := c.ToggleChecklistItem(ctx, issueID, itemID, subject, done)
		post(func() {
			if m.client != c {
				return
			}
			delete(m.checklistBusy, itemID)
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				if cur := m.findTab(tab.Key); cur == tab && tab.detail.seq == detailSeq {
					for i := range cur.Issue.Checklists {
						if cur.Issue.Checklists[i].ID == itemID {
							cur.Issue.Checklists[i].Done = prevDone
							break
						}
					}
				}
				m.Message = "更新检查项失败：" + err.Error()
				return
			}
			// The version and editable fields must come from the same response.
			if m.findTab(tab.Key) == tab {
				m.loadTabMode(tab, !tab.Loading)
			}
		})
	}()
}
