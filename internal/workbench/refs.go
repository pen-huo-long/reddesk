package workbench

import (
	"context"
	"errors"
	"strings"
	"time"

	r "reddesk/internal/redmine"
)

func (m *Model) ensureIssueRefMaps() {
	if m.IssueRefs == nil {
		m.IssueRefs = make(map[int]r.IssueBrief)
	}
	if m.issueRefMissing == nil {
		m.issueRefMissing = make(map[int]bool)
	}
	if m.issueRefLoading == nil {
		m.issueRefLoading = make(map[int]bool)
	}
	if m.issueRefPending == nil {
		m.issueRefPending = make(map[int]bool)
	}
}

const (
	maxIssueRefs       = 1500
	maxIssueRefMissing = 1000
)

func (m *Model) putIssueBrief(b r.IssueBrief) bool {
	if b.ID <= 0 {
		return false
	}
	m.ensureIssueRefMaps()
	prev, ok := m.IssueRefs[b.ID]
	if ok {
		if b.Tracker == "" {
			b.Tracker = prev.Tracker
		}
		if b.Subject == "" {
			b.Subject = prev.Subject
		}
		if b.Status == "" {
			b.Status = prev.Status
		}
		if b.Priority == "" {
			b.Priority = prev.Priority
		}
		if b.Assignee == "" {
			b.Assignee = prev.Assignee
		}
		if b.Project.ID == 0 {
			b.Project = prev.Project
		}
		if b.Progress == 0 && prev.Progress != 0 {
			b.Progress = prev.Progress
		}
		if !b.Closed && prev.Closed && b.Status == prev.Status {
			b.Closed = true
		}
		if prev == b {
			return false
		}
	} else {
		m.issueRefOrder = append(m.issueRefOrder, b.ID)
	}
	m.IssueRefs[b.ID] = b
	delete(m.issueRefMissing, b.ID)
	for len(m.IssueRefs) > maxIssueRefs && len(m.issueRefOrder) > 0 {
		evictID := m.issueRefOrder[0]
		m.issueRefOrder = m.issueRefOrder[1:]
		delete(m.IssueRefs, evictID)
	}
	m.IssueRefVer++
	return true
}

func (m *Model) CacheIssue(x r.Issue) {
	if x.ID <= 0 {
		return
	}
	m.putIssueBrief(r.IssueBrief{
		ID:       x.ID,
		Tracker:  x.Tracker.Name,
		Subject:  x.Subject,
		Status:   x.Status.Name,
		Priority: x.Priority.Name,
		Assignee: x.Assignee.Name,
		Project:  x.Project,
		Progress: x.Progress,
		Closed:   r.IsDimmedIssueStatus(x.Status.Name, x.Status.IsClosed, x.Closed),
	})
	if x.Parent.ID > 0 && strings.TrimSpace(x.Parent.Subject) != "" {
		m.putIssueBrief(r.IssueBrief{
			ID:      x.Parent.ID,
			Tracker: x.ParentTracker,
			Subject: x.Parent.Subject,
			Status:  x.ParentStatus,
			Closed:  r.IsDimmedIssueStatus(x.ParentStatus, false, ""),
		})
	}
	for _, ch := range x.Children {
		if ch.ID > 0 && strings.TrimSpace(ch.Subject) != "" {
			m.putIssueBrief(r.IssueBrief{
				ID:       ch.ID,
				Tracker:  ch.Tracker.Name,
				Subject:  ch.Subject,
				Status:   ch.Status,
				Assignee: ch.Assignee,
				Progress: ch.Progress,
				Closed:   r.IsDimmedIssueStatus(ch.Status, false, ""),
			})
		}
	}
	for _, rel := range x.Relations {
		other := rel.To
		if other == x.ID {
			other = rel.From
		}
		if other > 0 && strings.TrimSpace(rel.Subject) != "" {
			m.putIssueBrief(r.IssueBrief{
				ID:       other,
				Tracker:  rel.Tracker,
				Subject:  rel.Subject,
				Status:   rel.Status,
				Assignee: rel.Assignee,
				Progress: rel.Progress,
				Closed:   r.IsDimmedIssueStatus(rel.Status, false, ""),
			})
		}
	}
}

func (m *Model) CacheRows(rows []r.Row) {
	for _, row := range rows {
		if row.Wiki != "" || row.ID <= 0 {
			continue
		}
		m.putIssueBrief(r.IssueBrief{
			ID:       row.ID,
			Tracker:  row.Kind,
			Subject:  row.Title,
			Status:   row.State,
			Priority: row.Priority,
			Assignee: row.Owner,
			Progress: row.Progress,
			Closed:   r.IsDimmedIssueStatus(row.State, false, ""),
		})
	}
}

func (m *Model) EnsureIssueRefs(ids []int, debounce time.Duration) {
	if m.client == nil || len(ids) == 0 {
		return
	}
	m.ensureIssueRefMaps()
	var missing []int
	seen := make(map[int]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if _, ok := m.IssueRefs[id]; ok {
			continue
		}
		if m.issueRefMissing[id] || m.issueRefLoading[id] {
			continue
		}
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return
	}
	if debounce > 0 {
		for _, id := range missing {
			m.issueRefPending[id] = true
		}
		if m.issueRefTimer != nil {
			m.issueRefTimer.Stop()
		}
		post := m.post
		m.issueRefTimer = time.AfterFunc(debounce, func() {
			if post != nil {
				post(m.flushPendingIssueRefs)
			}
		})
		return
	}
	m.fetchIssueRefs(missing)
}

func (m *Model) flushPendingIssueRefs() {
	m.issueRefTimer = nil
	if m.client == nil || len(m.issueRefPending) == 0 {
		return
	}
	batch := make([]int, 0, len(m.issueRefPending))
	for id := range m.issueRefPending {
		delete(m.issueRefPending, id)
		if _, ok := m.IssueRefs[id]; ok {
			continue
		}
		if m.issueRefMissing[id] || m.issueRefLoading[id] {
			continue
		}
		batch = append(batch, id)
	}
	if len(batch) > 0 {
		m.fetchIssueRefs(batch)
	}
}

func (m *Model) fetchIssueRefs(batch []int) {
	c := m.client
	ctx := m.ctx
	post := m.post
	if c == nil || len(batch) == 0 || post == nil {
		return
	}
	for _, id := range batch {
		m.issueRefLoading[id] = true
	}
	go func() {
		found, err := lookupRefs(ctx, c, batch)
		post(func() {
			if m.client != c {
				return
			}
			m.ensureIssueRefMaps()
			if errors.Is(err, r.Status(401)) {
				m.Logout(err.Error())
				return
			}
			for _, id := range batch {
				delete(m.issueRefLoading, id)
				if brief, ok := found[id]; ok {
					m.putIssueBrief(brief)
				} else if err == nil {
					if len(m.issueRefMissing) >= maxIssueRefMissing {
						clear(m.issueRefMissing)
					}
					m.issueRefMissing[id] = true
				}
			}
		})
	}()
}

// Only successful lookups can establish a negative cache entry.
func lookupRefs(ctx context.Context, c reader, batch []int) (map[int]r.IssueBrief, error) {
	for attempt := 0; ; attempt++ {
		found, err := c.IssueBriefs(ctx, batch)
		var status r.Status
		if err == nil || attempt >= 2 || ctx.Err() != nil || errors.As(err, &status) && status < 500 && status != 429 {
			return found, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After((250 * time.Millisecond) << attempt):
		}
	}
}
