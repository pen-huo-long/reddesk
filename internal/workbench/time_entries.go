package workbench

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	r "reddesk/internal/redmine"
)

// ParseHours parses "1:30", "1.5", "2 h" or "1.5小时" into positive hours.
func ParseHours(raw string) (float64, error) {
	hours, err := parseHoursAllowZero(raw, false)
	return hours, err
}

func parseHoursAllowZero(raw string, allowZero bool) (float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimSuffix(s, "小时")
	s = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(s), "h"), "H")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("请输入工时，如 1.5 或 1:30")
	}
	var hours float64
	if strings.Contains(s, ":") {
		parts := strings.Split(s, ":")
		if len(parts) != 2 {
			return 0, errors.New("时间格式应为 H:MM，如 1:30")
		}
		hVal, errH := strconv.Atoi(strings.TrimSpace(parts[0]))
		mVal, errM := strconv.Atoi(strings.TrimSpace(parts[1]))
		if errH != nil || errM != nil || hVal < 0 || mVal < 0 || mVal >= 60 {
			return 0, errors.New("时间格式应为 H:MM（分钟 0～59），如 1:30")
		}
		hours = float64(hVal) + float64(mVal)/60.0
	} else {
		val, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, errors.New("请输入有效工时数字，如 1.5 或 1:30")
		}
		hours = val
	}
	if math.IsNaN(hours) || math.IsInf(hours, 0) || hours > 1000 || (!allowZero && hours <= 0) || (allowZero && hours < 0) {
		if allowZero {
			return 0, errors.New("时间必须为 0～1000 小时")
		}
		return 0, errors.New("工时必须大于 0 且不超过 1000 小时")
	}
	return math.Round(hours*100) / 100, nil
}

// ── 登记工时草稿（独立提交） ───────────────────────────────────────────────────

type TimeEntryDraft struct {
	Open       bool
	IssueID    int
	ProjectID  int
	SpentOn    string
	Hours      string
	ActivityID int
	Comments   string
	Submitting bool
	Err        string
}

func (m *Model) TimeDraft(issueID int) *TimeEntryDraft {
	if m.TimeDrafts == nil {
		m.TimeDrafts = make(map[int]*TimeEntryDraft)
	}
	d := m.TimeDrafts[issueID]
	if d == nil {
		d = &TimeEntryDraft{}
		m.TimeDrafts[issueID] = d
	}
	return d
}

func (m *Model) OpenTimeEntry(issue r.Issue) {
	if issue.ID <= 0 {
		return
	}
	d := m.TimeDraft(issue.ID)
	d.Open = true
	d.IssueID = issue.ID
	d.ProjectID = issue.Project.ID
	if strings.TrimSpace(d.SpentOn) == "" {
		d.SpentOn = time.Now().Format("2006-01-02")
	}
	if d.ActivityID == 0 && len(m.Catalog.Activities) > 0 {
		d.ActivityID = m.Catalog.Activities[0].ID
	}
	d.Err = ""
}

func (m *Model) CloseTimeEntry(issueID int) {
	d := m.TimeDrafts[issueID]
	if d == nil || d.Submitting {
		return
	}
	*d = TimeEntryDraft{}
}

func (m *Model) SubmitTimeEntry(issueID int) {
	if issueID <= 0 || m.client == nil {
		return
	}
	d := m.TimeDraft(issueID)
	if d.Submitting {
		return
	}
	hrs, err := ParseHours(d.Hours)
	if err != nil {
		d.Err = err.Error()
		return
	}
	spentOn := strings.TrimSpace(d.SpentOn)
	if spentOn == "" {
		spentOn = time.Now().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", spentOn); err != nil {
		d.Err = "日期格式应为 YYYY-MM-DD"
		return
	}
	if d.ActivityID <= 0 {
		d.Err = "请选择工时活动"
		return
	}
	req := r.CreateTimeEntryRequest{
		IssueID:    issueID,
		ProjectID:  d.ProjectID,
		SpentOn:    spentOn,
		Hours:      hrs,
		ActivityID: d.ActivityID,
		Comments:   strings.TrimSpace(d.Comments),
	}
	d.Submitting = true
	d.Err = ""
	c := m.client
	ctx := m.ctx
	post := m.post
	go func() {
		_, err := c.CreateTimeEntry(ctx, req)
		post(func() {
			if m.client != c {
				return
			}
			cur := m.TimeDraft(issueID)
			cur.Submitting = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				cur.Err = err.Error()
				return
			}
			*cur = TimeEntryDraft{}
			m.Message = fmt.Sprintf("已登记工时 %.2g h", hrs)
			m.ReloadTab(fmt.Sprintf("issue:%d", issueID))
			m.RefreshWeekTimeWidgets()
		})
	}()
}

// ── 编辑已有工时记录 ──────────────────────────────────────────────────────────

type TimeEntryEditDraft struct {
	Open          bool
	EntryID       int
	OrigIssueID   int
	IssueID       int
	ProjectID     int
	ProjectName   string
	IssueText     string
	IssueTracker  string
	Subject       string
	SpentOn       string
	Hours         string
	ActivityID    int
	Comments      string
	LookupID      int
	LookupBusy    bool
	LookupErr     string
	ConfirmDelete bool
	Deleting      bool
	Submitting    bool
	Err           string
}

func parseTimeEditIssueID(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, true
	}
	s = strings.TrimLeft(s, "#")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	id, err := strconv.Atoi(s)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func (m *Model) OpenTimeEntryEdit(e r.TimeEntry) {
	if e.ID <= 0 {
		return
	}
	m.timeEditLookup.stop()
	actID := e.Activity.ID
	if actID == 0 && len(m.Catalog.Activities) > 0 {
		actID = m.Catalog.Activities[0].ID
	}
	spent := strings.TrimSpace(e.SpentOn)
	if spent == "" {
		spent = time.Now().Format("2006-01-02")
	}
	issueText := ""
	tracker := ""
	lookupID := 0
	if e.IssueID > 0 {
		issueText = strconv.Itoa(e.IssueID)
		lookupID = e.IssueID
		if brief, ok := m.IssueRefs[e.IssueID]; ok {
			tracker = brief.Tracker
		}
	}
	m.TimeEdit = &TimeEntryEditDraft{
		Open:         true,
		EntryID:      e.ID,
		OrigIssueID:  e.IssueID,
		IssueID:      e.IssueID,
		ProjectID:    e.Project.ID,
		ProjectName:  e.Project.Name,
		IssueText:    issueText,
		IssueTracker: tracker,
		Subject:      e.Subject,
		SpentOn:      spent,
		Hours:        fmt.Sprintf("%g", e.Hours),
		ActivityID:   actID,
		Comments:     e.Comments,
		LookupID:     lookupID,
	}
	if e.IssueID > 0 && (e.Subject == "" || e.Project.ID == 0 || tracker == "") {
		m.TimeEdit.LookupID = 0
		m.LookupTimeEditIssue(issueText)
	}
}

func (m *Model) CloseTimeEntryEdit() {
	if m.TimeEdit == nil || m.TimeEdit.Submitting || m.TimeEdit.Deleting {
		return
	}
	m.timeEditLookup.stop()
	m.TimeEdit = nil
}

func (m *Model) LookupTimeEditIssue(raw string) {
	d := m.TimeEdit
	if d == nil || !d.Open || d.Submitting || d.Deleting {
		return
	}
	d.IssueText = raw
	id, ok := parseTimeEditIssueID(raw)
	if !ok {
		m.timeEditLookup.stop()
		d.IssueID = 0
		d.IssueTracker = ""
		d.Subject = ""
		d.LookupID = 0
		d.LookupBusy = false
		d.LookupErr = "请输入有效的工单号（如 12345）"
		return
	}
	if id == 0 {
		m.timeEditLookup.stop()
		d.IssueID = 0
		d.IssueTracker = ""
		d.Subject = ""
		d.LookupID = 0
		d.LookupBusy = false
		d.LookupErr = ""
		return
	}
	if d.LookupID == id && !d.LookupBusy && d.LookupErr == "" {
		return
	}
	if brief, exists := m.IssueRefs[id]; exists && brief.Subject != "" && brief.Project.ID > 0 {
		m.timeEditLookup.stop()
		d.IssueID = id
		d.IssueTracker = brief.Tracker
		d.Subject = brief.Subject
		d.ProjectID = brief.Project.ID
		d.ProjectName = brief.Project.Name
		d.LookupID = id
		d.LookupBusy = false
		d.LookupErr = ""
		return
	}
	c := m.client
	if c == nil {
		return
	}
	entryID := d.EntryID
	ctx, seq := m.timeEditLookup.begin(m.ctx)
	d.LookupID = id
	d.LookupBusy = true
	d.LookupErr = ""
	post := m.post
	go func() {
		issue, err := c.Issue(ctx, id)
		post(func() {
			if seq != m.timeEditLookup.seq || m.client != c {
				return
			}
			cur := m.TimeEdit
			if cur == nil || !cur.Open || cur.EntryID != entryID || cur.LookupID != id {
				return
			}
			cur.LookupBusy = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				cur.IssueID = 0
				cur.IssueTracker = ""
				cur.Subject = ""
				if errors.Is(err, r.Status(404)) {
					cur.LookupErr = fmt.Sprintf("未找到工单 #%d", id)
				} else if errors.Is(err, r.Status(403)) {
					cur.LookupErr = fmt.Sprintf("无权查看工单 #%d", id)
				} else {
					cur.LookupErr = err.Error()
				}
				return
			}
			m.CacheIssue(issue)
			cur.IssueID = issue.ID
			cur.IssueTracker = issue.Tracker.Name
			cur.Subject = issue.Subject
			if issue.Project.ID > 0 {
				cur.ProjectID = issue.Project.ID
				cur.ProjectName = issue.Project.Name
			}
			cur.LookupErr = ""
		})
	}()
}

func (m *Model) SubmitTimeEntryEdit() {
	d := m.TimeEdit
	if d == nil || !d.Open || d.Submitting || d.Deleting || m.client == nil {
		return
	}
	issueText := strings.TrimSpace(d.IssueText)
	if issueText != "" {
		id, ok := parseTimeEditIssueID(issueText)
		if !ok || id <= 0 {
			d.Err = "请输入有效的工单号（如 12345）"
			return
		}
		if d.LookupBusy {
			d.Err = "正在识别问题所属项目，请稍候"
			return
		}
		if d.LookupErr != "" {
			d.Err = d.LookupErr
			return
		}
		if d.IssueID != id {
			m.LookupTimeEditIssue(issueText)
			d.Err = "正在识别问题所属项目，请稍候"
			return
		}
	} else if d.ProjectID <= 0 {
		d.Err = "请输入关联问题单号"
		return
	}
	hrs, err := ParseHours(d.Hours)
	if err != nil {
		d.Err = err.Error()
		return
	}
	spentOn := strings.TrimSpace(d.SpentOn)
	if spentOn == "" {
		spentOn = time.Now().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", spentOn); err != nil {
		d.Err = "日期格式应为 YYYY-MM-DD"
		return
	}
	if d.ActivityID <= 0 {
		d.Err = "请选择工时活动"
		return
	}
	entryID := d.EntryID
	origIssueID := d.OrigIssueID
	issueID := d.IssueID
	req := r.UpdateTimeEntryRequest{
		ID:         entryID,
		IssueID:    issueID,
		ProjectID:  d.ProjectID,
		SpentOn:    spentOn,
		Hours:      hrs,
		ActivityID: d.ActivityID,
		Comments:   strings.TrimSpace(d.Comments),
	}
	d.Submitting = true
	d.Err = ""
	c := m.client
	ctx := m.ctx
	post := m.post
	go func() {
		err := c.UpdateTimeEntry(ctx, req)
		post(func() {
			if m.client != c {
				return
			}
			cur := m.TimeEdit
			if cur != nil && cur.EntryID == entryID {
				cur.Submitting = false
			}
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				if cur != nil && cur.EntryID == entryID {
					cur.Err = err.Error()
				}
				return
			}
			if cur != nil && cur.EntryID == entryID {
				m.timeEditLookup.stop()
				m.TimeEdit = nil
			}
			m.Message = fmt.Sprintf("已更新工时 %.2g h", hrs)
			m.RefreshWeekTimeWidgets()
			if origIssueID > 0 && m.findTab(fmt.Sprintf("issue:%d", origIssueID)) != nil {
				m.ReloadTab(fmt.Sprintf("issue:%d", origIssueID))
			}
			if issueID > 0 && issueID != origIssueID && m.findTab(fmt.Sprintf("issue:%d", issueID)) != nil {
				m.ReloadTab(fmt.Sprintf("issue:%d", issueID))
			}
		})
	}()
}

func (m *Model) DeleteTimeEntry() {
	d := m.TimeEdit
	if d == nil || !d.Open || d.Submitting || d.Deleting || m.client == nil {
		return
	}
	entryID := d.EntryID
	origIssueID := d.OrigIssueID
	d.Deleting = true
	d.Err = ""
	c := m.client
	ctx := m.ctx
	post := m.post
	go func() {
		err := c.DeleteTimeEntry(ctx, entryID)
		post(func() {
			if m.client != c {
				return
			}
			cur := m.TimeEdit
			if cur != nil && cur.EntryID == entryID {
				cur.Deleting = false
			}
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				if cur != nil && cur.EntryID == entryID {
					cur.Err = err.Error()
				}
				return
			}
			if cur != nil && cur.EntryID == entryID {
				m.timeEditLookup.stop()
				m.TimeEdit = nil
			}
			m.Message = "已删除工时记录"
			m.RefreshWeekTimeWidgets()
			if origIssueID > 0 && m.findTab(fmt.Sprintf("issue:%d", origIssueID)) != nil {
				m.ReloadTab(fmt.Sprintf("issue:%d", origIssueID))
			}
		})
	}()
}
