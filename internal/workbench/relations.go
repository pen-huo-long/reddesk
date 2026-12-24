package workbench

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	r "reddesk/internal/redmine"
)

type RelationDraft struct {
	Open         bool
	RelationType string
	TargetText   string
	Submitting   bool
	Err          string
}

func (m *Model) RelationDraft(issueID int) *RelationDraft {
	if m.RelationDrafts == nil {
		m.RelationDrafts = make(map[int]*RelationDraft)
	}
	d := m.RelationDrafts[issueID]
	if d == nil {
		d = &RelationDraft{RelationType: "relates"}
		m.RelationDrafts[issueID] = d
	} else if d.RelationType == "" {
		d.RelationType = "relates"
	}
	return d
}

func (m *Model) SubmitRelation(issueID int) {
	c := m.client
	if c == nil || issueID <= 0 {
		return
	}
	d := m.RelationDraft(issueID)
	if d.Submitting {
		return
	}
	raw := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(d.TargetText), "#"))
	targetID, err := strconv.Atoi(raw)
	if err != nil || targetID <= 0 {
		d.Err = "请输入有效的工单编号"
		return
	}
	if targetID == issueID {
		d.Err = "不能关联当前工单自身"
		return
	}
	relType := d.RelationType
	if relType == "" {
		relType = "relates"
	}
	d.Submitting = true
	d.Err = ""
	ctx := m.ctx
	post := m.post
	go func() {
		_, err := c.CreateRelation(ctx, issueID, targetID, relType)
		post(func() {
			if m.client != c {
				return
			}
			cur := m.RelationDraft(issueID)
			cur.Submitting = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				cur.Err = err.Error()
				return
			}
			*cur = RelationDraft{RelationType: "relates"}
			m.Message = fmt.Sprintf("已添加关联 #%d", targetID)
			m.ReloadTab(fmt.Sprintf("issue:%d", issueID))
		})
	}()
}
