package workbench

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	r "reddesk/internal/redmine"
)

type DraftAttachment struct {
	ID          uint64
	Path        string
	Filename    string
	Size        int64
	Token       string
	ContentType string
	Uploading   bool
	Err         string
}

func hasUploading(list []DraftAttachment) bool {
	for _, a := range list {
		if a.Uploading {
			return true
		}
	}
	return false
}

func collectUploadTokens(list []DraftAttachment) ([]r.UploadToken, error) {
	var uploads []r.UploadToken
	for _, a := range list {
		if a.Err != "" || strings.TrimSpace(a.Token) == "" {
			return nil, errors.New("存在未就绪的附件，请先重试或移除")
		}
		uploads = append(uploads, r.UploadToken{
			Token:       a.Token,
			Filename:    a.Filename,
			ContentType: a.ContentType,
		})
	}
	return uploads, nil
}

// ParseHours parses "1:30", "1.5", "2 h" or "1.5小时" into positive hours.
func ParseHours(raw string) (float64, error) {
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
	if math.IsNaN(hours) || math.IsInf(hours, 0) || hours <= 0 || hours > 1000 {
		return 0, errors.New("工时必须大于 0 且不超过 1000 小时")
	}
	return math.Round(hours*100) / 100, nil
}

func (m *Model) startUploadFor(attachments func() *[]DraftAttachment, id uint64, filePath string) {
	c := m.client
	if c == nil {
		return
	}
	post := m.post
	ctx := m.ctx
	go func() {
		info, err := os.Stat(filePath)
		if err != nil {
			err = errors.New("无法读取所选文件")
		} else if info.IsDir() {
			err = errors.New("不支持直接上传目录")
		} else if info.Size() > r.MaxUploadBytes {
			err = errors.New("附件超过 50 MiB 上限")
		}
		var data []byte
		if err == nil {
			data, err = os.ReadFile(filePath)
			if err != nil {
				err = errors.New("读取文件内容失败")
			}
		}
		var tok r.UploadToken
		if err == nil {
			tok, err = c.UploadAttachment(ctx, filepath.Base(filePath), data)
		}
		post(func() {
			if m.client != c {
				return
			}
			listPtr := attachments()
			if listPtr == nil {
				return
			}
			list := *listPtr
			idx := slices.IndexFunc(list, func(a DraftAttachment) bool { return a.ID == id })
			if idx < 0 {
				return
			}
			list[idx].Uploading = false
			if info != nil && !info.IsDir() {
				list[idx].Size = info.Size()
			}
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				list[idx].Err = err.Error()
				return
			}
			list[idx].Token = tok.Token
			list[idx].ContentType = tok.ContentType
			list[idx].Err = ""
		})
	}()
}

// ── 评论草稿 ──────────────────────────────────────────────────────────────────

type CommentDraft struct {
	Notes       string
	Private     bool
	Preview     bool
	Attachments []DraftAttachment
	Submitting  bool
	Err         string
}

func (d *CommentDraft) Uploading() bool {
	if d == nil {
		return false
	}
	return hasUploading(d.Attachments)
}

func (m *Model) CommentDraft(issueID int) *CommentDraft {
	if m.CommentDrafts == nil {
		m.CommentDrafts = make(map[int]*CommentDraft)
	}
	d := m.CommentDrafts[issueID]
	if d == nil {
		d = &CommentDraft{}
		m.CommentDrafts[issueID] = d
	}
	return d
}

func (m *Model) QuoteJournal(issueID int, author, notes string) {
	if issueID <= 0 {
		return
	}
	d := m.CommentDraft(issueID)
	who := strings.TrimSpace(author)
	if who == "" {
		who = "未知用户"
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(notes), "\r\n", "\n"), "\n")
	var b strings.Builder
	if strings.TrimSpace(d.Notes) != "" {
		b.WriteString(strings.TrimRight(d.Notes, "\n"))
		b.WriteString("\n\n")
	}
	b.WriteString("> ")
	b.WriteString(who)
	b.WriteString(" 写道：\n")
	for _, line := range lines {
		b.WriteString("> ")
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	d.Notes = b.String()
	d.Preview = false
	d.Err = ""
}

func (m *Model) AddCommentFiles(issueID int, paths []string) {
	if issueID <= 0 || m.client == nil || len(paths) == 0 {
		return
	}
	d := m.CommentDraft(issueID)
	d.Err = ""
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		m.uploadSeq++
		id := m.uploadSeq
		d.Attachments = append(d.Attachments, DraftAttachment{
			ID:        id,
			Path:      p,
			Filename:  filepath.Base(p),
			Uploading: true,
		})
		m.startUploadFor(func() *[]DraftAttachment {
			cur := m.CommentDrafts[issueID]
			if cur == nil {
				return nil
			}
			return &cur.Attachments
		}, id, p)
	}
}

func (m *Model) RemoveCommentAttachment(issueID int, id uint64) {
	d := m.CommentDrafts[issueID]
	if d == nil {
		return
	}
	d.Attachments = slices.DeleteFunc(d.Attachments, func(a DraftAttachment) bool { return a.ID == id })
}

func (m *Model) RetryCommentAttachment(issueID int, id uint64) {
	d := m.CommentDrafts[issueID]
	if d == nil || m.client == nil {
		return
	}
	idx := slices.IndexFunc(d.Attachments, func(a DraftAttachment) bool { return a.ID == id })
	if idx < 0 || d.Attachments[idx].Uploading {
		return
	}
	d.Attachments[idx].Uploading = true
	d.Attachments[idx].Err = ""
	d.Attachments[idx].Token = ""
	m.startUploadFor(func() *[]DraftAttachment {
		cur := m.CommentDrafts[issueID]
		if cur == nil {
			return nil
		}
		return &cur.Attachments
	}, id, d.Attachments[idx].Path)
}

func (m *Model) ClearCommentDraft(issueID int) {
	d := m.CommentDrafts[issueID]
	if d == nil || d.Submitting {
		return
	}
	*d = CommentDraft{}
}

func (m *Model) SubmitComment(issueID int) {
	if issueID <= 0 || m.client == nil {
		return
	}
	d := m.CommentDraft(issueID)
	if d.Submitting || d.Uploading() {
		return
	}
	notes := strings.TrimSpace(d.Notes)
	if notes == "" && len(d.Attachments) == 0 {
		d.Err = "请输入评论内容或添加附件"
		return
	}
	uploads, err := collectUploadTokens(d.Attachments)
	if err != nil {
		d.Err = err.Error()
		return
	}
	d.Submitting = true
	d.Err = ""
	priv := d.Private
	c := m.client
	ctx := m.ctx
	post := m.post
	go func() {
		err := c.AddComment(ctx, issueID, notes, priv, uploads)
		post(func() {
			if m.client != c {
				return
			}
			cur := m.CommentDraft(issueID)
			cur.Submitting = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				cur.Err = err.Error()
				return
			}
			*cur = CommentDraft{}
			m.Message = "评论已发送"
			m.ReloadTab(fmt.Sprintf("issue:%d", issueID))
		})
	}()
}

// ── 工单编辑草稿（Diff + 并发冲突检测） ─────────────────────────────────────────

type IssueEditDraft struct {
	Open         bool
	Base         r.Issue
	Subject      string
	Description  string
	StatusID     int
	TrackerID    int
	PriorityID   int
	AssignedToID int
	VersionID    int
	CategoryID   int
	Progress     int
	Start        string
	Due          string
	Estimate     string
	Notes        string
	PrivateNotes bool
	Attachments  []DraftAttachment
	Submitting   bool
	Err          string
	Conflict     *r.ConflictError
}

func (d *IssueEditDraft) Uploading() bool {
	if d == nil {
		return false
	}
	return hasUploading(d.Attachments)
}

func (m *Model) EditDraft(issueID int) *IssueEditDraft {
	if m.EditDrafts == nil {
		m.EditDrafts = make(map[int]*IssueEditDraft)
	}
	d := m.EditDrafts[issueID]
	if d == nil {
		d = &IssueEditDraft{}
		m.EditDrafts[issueID] = d
	}
	return d
}

func resetEditFields(d *IssueEditDraft, issue r.Issue) {
	est := ""
	if issue.Estimate != nil {
		est = strconv.FormatFloat(*issue.Estimate, 'f', -1, 64)
	}
	d.Base = issue
	d.Subject = issue.Subject
	d.Description = issue.Description
	d.StatusID = issue.Status.ID
	d.TrackerID = issue.Tracker.ID
	d.PriorityID = issue.Priority.ID
	d.AssignedToID = issue.Assignee.ID
	d.VersionID = issue.Version.ID
	d.CategoryID = issue.Category.ID
	d.Progress = issue.Progress
	d.Start = issue.Start
	d.Due = issue.Due
	d.Estimate = est
	d.Err = ""
	d.Conflict = nil
}

func (m *Model) OpenIssueEdit(issue r.Issue) {
	if issue.ID <= 0 {
		return
	}
	d := m.EditDraft(issue.ID)
	if !d.Open || d.Base.ID != issue.ID {
		*d = IssueEditDraft{Open: true}
		resetEditFields(d, issue)
	} else {
		d.Open = true
	}
	if issue.Project.ID > 0 {
		m.LoadProjectOptions(issue.Project.ID)
	}
}

func (m *Model) CloseIssueEdit(issueID int) {
	d := m.EditDrafts[issueID]
	if d == nil || d.Submitting {
		return
	}
	*d = IssueEditDraft{}
}

func (m *Model) AddEditFiles(issueID int, paths []string) {
	if issueID <= 0 || m.client == nil || len(paths) == 0 {
		return
	}
	d := m.EditDraft(issueID)
	d.Err = ""
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		m.uploadSeq++
		id := m.uploadSeq
		d.Attachments = append(d.Attachments, DraftAttachment{
			ID:        id,
			Path:      p,
			Filename:  filepath.Base(p),
			Uploading: true,
		})
		m.startUploadFor(func() *[]DraftAttachment {
			cur := m.EditDrafts[issueID]
			if cur == nil {
				return nil
			}
			return &cur.Attachments
		}, id, p)
	}
}

func (m *Model) RemoveEditAttachment(issueID int, id uint64) {
	d := m.EditDrafts[issueID]
	if d == nil {
		return
	}
	d.Attachments = slices.DeleteFunc(d.Attachments, func(a DraftAttachment) bool { return a.ID == id })
}

func (m *Model) RetryEditAttachment(issueID int, id uint64) {
	d := m.EditDrafts[issueID]
	if d == nil || m.client == nil {
		return
	}
	idx := slices.IndexFunc(d.Attachments, func(a DraftAttachment) bool { return a.ID == id })
	if idx < 0 || d.Attachments[idx].Uploading {
		return
	}
	d.Attachments[idx].Uploading = true
	d.Attachments[idx].Err = ""
	d.Attachments[idx].Token = ""
	m.startUploadFor(func() *[]DraftAttachment {
		cur := m.EditDrafts[issueID]
		if cur == nil {
			return nil
		}
		return &cur.Attachments
	}, id, d.Attachments[idx].Path)
}

func BuildIssuePatch(d *IssueEditDraft) (r.IssuePatch, bool, error) {
	var p r.IssuePatch
	changed := false

	subj := strings.TrimSpace(d.Subject)
	if subj == "" {
		return p, false, errors.New("请填写工单标题")
	}
	if subj != d.Base.Subject {
		p.Subject = &subj
		changed = true
	}
	if d.Description != d.Base.Description {
		desc := d.Description
		p.Description = &desc
		changed = true
	}
	if len(d.Base.Allowed) > 0 && d.StatusID > 0 && d.StatusID != d.Base.Status.ID {
		v := d.StatusID
		p.StatusID = &v
		changed = true
	}
	if d.TrackerID > 0 && d.TrackerID != d.Base.Tracker.ID {
		v := d.TrackerID
		p.TrackerID = &v
		changed = true
	}
	if d.PriorityID > 0 && d.PriorityID != d.Base.Priority.ID {
		v := d.PriorityID
		p.PriorityID = &v
		changed = true
	}
	if d.AssignedToID != d.Base.Assignee.ID {
		v := d.AssignedToID
		p.AssignedToID = &v
		changed = true
	}
	if d.VersionID != d.Base.Version.ID {
		v := d.VersionID
		p.VersionID = &v
		changed = true
	}
	if d.CategoryID != d.Base.Category.ID {
		v := d.CategoryID
		p.CategoryID = &v
		changed = true
	}
	if d.Progress >= 0 && d.Progress <= 100 && d.Progress != d.Base.Progress {
		v := d.Progress
		p.Progress = &v
		changed = true
	}
	start := strings.TrimSpace(d.Start)
	if start != d.Base.Start {
		if start != "" {
			if _, err := time.Parse("2006-01-02", start); err != nil {
				return p, false, errors.New("开始日期格式应为 YYYY-MM-DD")
			}
		}
		p.Start = &start
		changed = true
	}
	due := strings.TrimSpace(d.Due)
	if due != d.Base.Due {
		if due != "" {
			if _, err := time.Parse("2006-01-02", due); err != nil {
				return p, false, errors.New("截止日期格式应为 YYYY-MM-DD")
			}
		}
		p.Due = &due
		changed = true
	}
	estRaw := strings.TrimSpace(d.Estimate)
	if estRaw == "" {
		if d.Base.Estimate != nil {
			p.ClearEstimate = true
			changed = true
		}
	} else {
		est, err := strconv.ParseFloat(estRaw, 64)
		if err != nil || est < 0 || math.IsNaN(est) || math.IsInf(est, 0) {
			return p, false, errors.New("预估工时必须为非负数字")
		}
		if d.Base.Estimate == nil || math.Abs(est-*d.Base.Estimate) > 1e-6 {
			p.Estimate = &est
			changed = true
		}
	}
	if notes := strings.TrimSpace(d.Notes); notes != "" {
		p.Notes = notes
		p.PrivateNotes = d.PrivateNotes
		changed = true
	}
	if len(d.Attachments) > 0 {
		uploads, err := collectUploadTokens(d.Attachments)
		if err != nil {
			return p, false, err
		}
		p.Uploads = uploads
		changed = true
	}
	return p, changed, nil
}

func (m *Model) SubmitIssueEdit(issueID int, forceOverwrite bool) {
	if issueID <= 0 || m.client == nil {
		return
	}
	d := m.EditDraft(issueID)
	if d.Submitting || d.Uploading() {
		return
	}
	patch, changed, err := BuildIssuePatch(d)
	if err != nil {
		d.Err = err.Error()
		return
	}
	if !changed {
		d.Err = "没有检测到字段变更"
		return
	}
	expected := d.Base.Updated
	if forceOverwrite && d.Conflict != nil && d.Conflict.ActualUpdated != "" {
		expected = d.Conflict.ActualUpdated
	}
	d.Submitting = true
	d.Err = ""
	c := m.client
	ctx := m.ctx
	post := m.post
	go func() {
		err := c.UpdateIssue(ctx, issueID, expected, patch)
		post(func() {
			if m.client != c {
				return
			}
			cur := m.EditDraft(issueID)
			cur.Submitting = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				var ce *r.ConflictError
				if errors.As(err, &ce) {
					cur.Conflict = ce
					cur.Err = ce.Error()
					return
				}
				cur.Err = err.Error()
				return
			}
			*cur = IssueEditDraft{}
			m.Message = "工单已更新"
			m.ReloadTab(fmt.Sprintf("issue:%d", issueID))
			m.RefreshIssueWidgets()
		})
	}()
}

func (m *Model) AcceptConflictRefresh(issueID int) {
	d := m.EditDrafts[issueID]
	if d == nil || d.Conflict == nil {
		return
	}
	resetEditFields(d, d.Conflict.Issue)
	d.Notes = ""
	d.PrivateNotes = false
	d.Attachments = nil
	m.ReloadTab(fmt.Sprintf("issue:%d", issueID))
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

// ── 新建工单 / 建子任务草稿 ─────────────────────────────────────────────────────

type NewIssueDraft struct {
	Open         bool
	ParentID     int
	ParentTitle  string
	ProjectID    int
	TrackerID    int
	StatusID     int
	PriorityID   int
	Subject      string
	Description  string
	AssignedToID int
	VersionID    int
	CategoryID   int
	Progress     int
	Start        string
	Due          string
	Estimate     string
	Private      bool
	Attachments  []DraftAttachment
	Submitting   bool
	Err          string
}

func (d *NewIssueDraft) Uploading() bool {
	if d == nil {
		return false
	}
	return hasUploading(d.Attachments)
}

func (m *Model) OpenNewIssue(parent *r.Issue) {
	d := &NewIssueDraft{Open: true}
	if parent != nil && parent.ID > 0 {
		d.ParentID = parent.ID
		d.ParentTitle = parent.Subject
		d.ProjectID = parent.Project.ID
		d.VersionID = parent.Version.ID
		d.CategoryID = parent.Category.ID
		d.PriorityID = parent.Priority.ID
	}
	if d.ProjectID == 0 && len(m.Catalog.Projects) > 0 {
		d.ProjectID = m.Catalog.Projects[0].ID
	}
	if d.TrackerID == 0 && len(m.Catalog.Trackers) > 0 {
		d.TrackerID = m.Catalog.Trackers[0].ID
	}
	if d.StatusID == 0 && len(m.Catalog.Statuses) > 0 {
		d.StatusID = m.Catalog.Statuses[0].ID
	}
	if d.PriorityID == 0 && len(m.Catalog.Priorities) > 0 {
		d.PriorityID = m.Catalog.Priorities[0].ID
	}
	m.NewIssue = d
	if d.ProjectID > 0 {
		m.LoadProjectOptions(d.ProjectID)
	}
}

func (m *Model) SetNewIssueProject(projectID int) {
	d := m.NewIssue
	if d == nil || projectID == d.ProjectID {
		return
	}
	d.ProjectID = projectID
	d.AssignedToID = 0
	d.VersionID = 0
	d.CategoryID = 0
	if projectID > 0 {
		m.LoadProjectOptions(projectID)
	}
}

func (m *Model) CloseNewIssue() {
	if m.NewIssue == nil || m.NewIssue.Submitting {
		return
	}
	m.NewIssue = nil
}

func (m *Model) AddNewIssueFiles(paths []string) {
	d := m.NewIssue
	if d == nil || m.client == nil || len(paths) == 0 {
		return
	}
	d.Err = ""
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		m.uploadSeq++
		id := m.uploadSeq
		d.Attachments = append(d.Attachments, DraftAttachment{
			ID:        id,
			Path:      p,
			Filename:  filepath.Base(p),
			Uploading: true,
		})
		m.startUploadFor(func() *[]DraftAttachment {
			if m.NewIssue == nil {
				return nil
			}
			return &m.NewIssue.Attachments
		}, id, p)
	}
}

func (m *Model) RemoveNewIssueAttachment(id uint64) {
	if m.NewIssue == nil {
		return
	}
	m.NewIssue.Attachments = slices.DeleteFunc(m.NewIssue.Attachments, func(a DraftAttachment) bool { return a.ID == id })
}

func (m *Model) RetryNewIssueAttachment(id uint64) {
	d := m.NewIssue
	if d == nil || m.client == nil {
		return
	}
	idx := slices.IndexFunc(d.Attachments, func(a DraftAttachment) bool { return a.ID == id })
	if idx < 0 || d.Attachments[idx].Uploading {
		return
	}
	d.Attachments[idx].Uploading = true
	d.Attachments[idx].Err = ""
	d.Attachments[idx].Token = ""
	m.startUploadFor(func() *[]DraftAttachment {
		if m.NewIssue == nil {
			return nil
		}
		return &m.NewIssue.Attachments
	}, id, d.Attachments[idx].Path)
}

func (m *Model) SubmitNewIssue() {
	d := m.NewIssue
	if d == nil || m.client == nil || d.Submitting || d.Uploading() {
		return
	}
	if d.ProjectID <= 0 {
		d.Err = "请选择项目"
		return
	}
	subj := strings.TrimSpace(d.Subject)
	if subj == "" {
		d.Err = "请填写工单标题"
		return
	}
	start := strings.TrimSpace(d.Start)
	if start != "" {
		if _, err := time.Parse("2006-01-02", start); err != nil {
			d.Err = "开始日期格式应为 YYYY-MM-DD"
			return
		}
	}
	due := strings.TrimSpace(d.Due)
	if due != "" {
		if _, err := time.Parse("2006-01-02", due); err != nil {
			d.Err = "截止日期格式应为 YYYY-MM-DD"
			return
		}
	}
	var estPtr *float64
	if estRaw := strings.TrimSpace(d.Estimate); estRaw != "" {
		val, err := strconv.ParseFloat(estRaw, 64)
		if err != nil || val < 0 || math.IsNaN(val) || math.IsInf(val, 0) {
			d.Err = "预估工时必须为非负数字"
			return
		}
		estPtr = &val
	}
	uploads, err := collectUploadTokens(d.Attachments)
	if err != nil {
		d.Err = err.Error()
		return
	}
	prog := min(max(d.Progress, 0), 100)
	req := r.CreateIssueRequest{
		ProjectID:    d.ProjectID,
		TrackerID:    d.TrackerID,
		StatusID:     d.StatusID,
		PriorityID:   d.PriorityID,
		Subject:      subj,
		Description:  d.Description,
		AssignedToID: d.AssignedToID,
		VersionID:    d.VersionID,
		CategoryID:   d.CategoryID,
		ParentID:     d.ParentID,
		Start:        start,
		Due:          due,
		Estimate:     estPtr,
		Progress:     &prog,
		Private:      d.Private,
		Uploads:      uploads,
	}
	parentID := d.ParentID
	d.Submitting = true
	d.Err = ""
	c := m.client
	ctx := m.ctx
	post := m.post
	go func() {
		created, err := c.CreateIssue(ctx, req)
		post(func() {
			if m.client != c {
				return
			}
			cur := m.NewIssue
			if cur != nil {
				cur.Submitting = false
			}
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				if cur != nil {
					cur.Err = err.Error()
				}
				return
			}
			m.NewIssue = nil
			m.Message = fmt.Sprintf("已创建工单 #%d", created.ID)
			if created.ID > 0 {
				m.OpenRow(r.Row{ID: created.ID, Title: created.Subject}, true)
			}
			if parentID > 0 {
				m.ReloadTab(fmt.Sprintf("issue:%d", parentID))
			}
			m.RefreshIssueWidgets()
		})
	}()
}
