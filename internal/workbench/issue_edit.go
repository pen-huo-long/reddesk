package workbench

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	r "reddesk/internal/redmine"
)

// ── 工单编辑草稿（Diff + 并发冲突检测 + 动态自定义字段） ─────────────────────────

type IssueEditDraft struct {
	Open            bool
	Base            r.Issue
	Subject         string
	Description     string
	StatusID        int
	TrackerID       int
	PriorityID      int
	AssignedToID    int
	AssigneeName    string
	VersionID       int
	CategoryID      int
	ParentID        string
	Progress        int
	Start           string
	Due             string
	Estimate        string
	CustomFields    []CustomFieldInput
	AllowedStatuses []r.Ref
	CoreFields      map[string]bool
	RequiredCore    map[string]bool
	SchemaKey       string
	Notes           string
	PrivateNotes    bool
	DescMode        string
	NotesMode       string
	Attachments     []DraftAttachment
	Submitting      bool
	Err             string
	Conflict        *r.ConflictError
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
		d = &IssueEditDraft{DescMode: "edit", NotesMode: "edit"}
		m.EditDrafts[issueID] = d
	} else {
		if d.DescMode == "" {
			d.DescMode = "edit"
		}
		if d.NotesMode == "" {
			d.NotesMode = "edit"
		}
	}
	return d
}

func resetEditFields(d *IssueEditDraft, issue r.Issue, cfDefs map[int]r.CustomFieldDef, schema *r.IssuePageMeta) {
	est := ""
	if issue.Estimate != nil {
		est = strconv.FormatFloat(*issue.Estimate, 'f', -1, 64)
	}
	parentID := ""
	if issue.Parent.ID > 0 {
		parentID = strconv.Itoa(issue.Parent.ID)
	}
	d.Base = issue
	d.Subject = issue.Subject
	d.Description = issue.Description
	d.StatusID = issue.Status.ID
	d.TrackerID = issue.Tracker.ID
	d.PriorityID = issue.Priority.ID
	d.AssignedToID = issue.Assignee.ID
	d.AssigneeName = issue.Assignee.Name
	d.VersionID = issue.Version.ID
	d.CategoryID = issue.Category.ID
	d.ParentID = parentID
	d.Progress = issue.Progress
	d.Start = issue.Start
	d.Due = issue.Due
	d.Estimate = est
	d.AllowedStatuses = slices.Clone(issue.Allowed)
	if schema != nil && len(schema.AllowedStatuses) > 0 && len(d.AllowedStatuses) == 0 {
		d.AllowedStatuses = slices.Clone(schema.AllowedStatuses)
	}
	d.CoreFields = nil
	d.RequiredCore = nil
	if schema != nil {
		if len(schema.CoreFields) > 0 {
			d.CoreFields = schema.CoreFields
		}
		if len(schema.RequiredCore) > 0 {
			d.RequiredCore = schema.RequiredCore
		}
	}
	d.SchemaKey = ""
	d.CustomFields = buildCustomFieldInputs(issue.Fields, cfDefs, schema)
	d.Err = ""
	d.Conflict = nil
}

func (m *Model) schemaForEditDraft(d *IssueEditDraft) (*r.IssuePageMeta, string) {
	if d == nil || d.Base.ID <= 0 {
		return nil, ""
	}
	if d.TrackerID == d.Base.Tracker.ID {
		if sc, ok := m.IssueSchemas[d.Base.ID]; ok && (len(sc.CustomFields) > 0 || len(sc.CoreFields) > 0) {
			return &sc, "issue:" + strconv.Itoa(d.Base.ID)
		}
	}
	exact := m.trackerSchemaKey(d.Base.Project.ID, d.TrackerID, d.StatusID)
	if sc, ok := m.TrackerSchemas[exact]; ok && (len(sc.CustomFields) > 0 || len(sc.CoreFields) > 0 || len(sc.AllowedStatuses) > 0) {
		return &sc, exact
	}
	base := m.TrackerFieldKey(d.Base.Project.ID, d.TrackerID)
	if sc, ok := m.TrackerSchemas[base]; ok && (len(sc.CustomFields) > 0 || len(sc.CoreFields) > 0 || len(sc.AllowedStatuses) > 0) {
		return &sc, base
	}
	return nil, ""
}

func (m *Model) OpenIssueEdit(issue r.Issue) {
	if issue.ID <= 0 {
		return
	}
	d := m.EditDraft(issue.ID)
	var scPtr *r.IssuePageMeta
	if sc, ok := m.IssueSchemas[issue.ID]; ok {
		scPtr = &sc
	}
	if !d.Open && d.Base.ID != issue.ID {
		*d = IssueEditDraft{Open: true, DescMode: "edit", NotesMode: "edit"}
		resetEditFields(d, issue, m.Catalog.CustomFields, scPtr)
	} else {
		d.Open = true
		if len(d.CustomFields) == 0 && len(issue.Fields) > 0 {
			d.CustomFields = buildCustomFieldInputs(issue.Fields, m.Catalog.CustomFields, scPtr)
		}
	}
	if issue.Project.ID > 0 {
		m.LoadProjectOptions(issue.Project.ID)
	}
	m.EnsureIssuePageMeta(issue.ID, issue.Project.ID, issue.Tracker.ID, false)
	m.SyncEditDraftSchemas()
}

// SetEditIssueTracker 在编辑工单时切换跟踪类型，动态刷新下方自定义字段、必填项与允许状态。
func (m *Model) SetEditIssueTracker(issueID, trackerID int) {
	d := m.EditDrafts[issueID]
	if d == nil || trackerID <= 0 || d.TrackerID == trackerID {
		return
	}
	d.TrackerID = trackerID
	d.SchemaKey = ""
	if d.Base.Project.ID > 0 {
		m.LoadTrackerSchema(d.Base.Project.ID, trackerID, d.StatusID)
	}
	m.syncSingleEditDraftSchema(d)
}

func (m *Model) SyncEditDraftSchemas() {
	for _, d := range m.EditDrafts {
		if d != nil && d.Open && d.Base.ID > 0 {
			m.syncSingleEditDraftSchema(d)
		}
	}
}

func (m *Model) syncSingleEditDraftSchema(d *IssueEditDraft) {
	if d == nil || d.Base.ID <= 0 {
		return
	}
	sc, scKey := m.schemaForEditDraft(d)
	if sc != nil {
		if len(sc.CoreFields) > 0 {
			d.CoreFields = sc.CoreFields
		}
		if len(sc.RequiredCore) > 0 {
			d.RequiredCore = sc.RequiredCore
		}
	}
	// 同跟踪类型：仅原位同步字段必填标记/选项/类型
	if d.TrackerID == d.Base.Tracker.ID {
		if len(d.AllowedStatuses) == 0 {
			if len(d.Base.Allowed) > 0 {
				d.AllowedStatuses = slices.Clone(d.Base.Allowed)
			} else if sc != nil && len(sc.AllowedStatuses) > 0 {
				d.AllowedStatuses = slices.Clone(sc.AllowedStatuses)
			}
		}
		if sc == nil || d.SchemaKey == scKey {
			return
		}
		d.CustomFields = buildCustomFieldInputs(refsWithDraftValues(d.Base.Fields, d.CustomFields), m.Catalog.CustomFields, sc)
		// 恢复 OrigValue 为工单原始值，避免误判变更
		origByID := make(map[int]string, len(d.Base.Fields))
		for _, f := range d.Base.Fields {
			origByID[f.ID] = formatFieldValue(f.Value)
		}
		for i := range d.CustomFields {
			d.CustomFields[i].OrigValue = origByID[d.CustomFields[i].ID]
		}
		d.SchemaKey = scKey
		return
	}

	// 已切换为其他跟踪类型：按目标 tracker 的字段清单重建，保留当前已输入的值
	baseKey := m.TrackerFieldKey(d.Base.Project.ID, d.TrackerID)
	tf, hasTF := m.TrackerFields[baseKey]
	if !hasTF || len(tf) == 0 {
		return
	}
	if sc != nil && len(sc.AllowedStatuses) > 0 {
		d.AllowedStatuses = slices.Clone(sc.AllowedStatuses)
		if !slices.ContainsFunc(d.AllowedStatuses, func(st r.Ref) bool { return st.ID == d.StatusID }) {
			d.StatusID = d.AllowedStatuses[0].ID
		}
	}
	targetTag := baseKey + ":" + scKey + ":" + strconv.Itoa(len(tf))
	if d.SchemaKey == targetTag {
		return
	}
	curByID := make(map[int]string, len(d.CustomFields))
	for _, old := range d.CustomFields {
		if old.ID > 0 {
			curByID[old.ID] = old.Value
		}
	}
	origByID := make(map[int]string, len(d.Base.Fields))
	for _, f := range d.Base.Fields {
		if f.ID > 0 {
			origByID[f.ID] = formatFieldValue(f.Value)
		}
	}
	next := buildCustomFieldInputs(tf, m.Catalog.CustomFields, sc)
	for i := range next {
		id := next[i].ID
		if v, ok := curByID[id]; ok {
			next[i].Value = v
		} else if v, ok := origByID[id]; ok {
			next[i].Value = v
		}
		next[i].OrigValue = origByID[id]
	}
	d.CustomFields = next
	d.SchemaKey = targetTag
}

func refsWithDraftValues(orig []r.Ref, cur []CustomFieldInput) []r.Ref {
	curMap := make(map[int]string, len(cur))
	for _, c := range cur {
		if c.ID > 0 {
			curMap[c.ID] = c.Value
		}
	}
	out := make([]r.Ref, len(orig))
	for i, f := range orig {
		cp := f
		if v, ok := curMap[f.ID]; ok {
			cp.Value = v
		}
		out[i] = cp
	}
	return out
}

func (m *Model) HideIssueEdit(issueID int) {
	d := m.EditDrafts[issueID]
	if d == nil {
		return
	}
	d.Open = false
}

func (d *IssueEditDraft) HasChanges() bool {
	if d == nil {
		return false
	}
	if strings.TrimSpace(d.Subject) != d.Base.Subject ||
		d.Description != d.Base.Description ||
		d.StatusID != d.Base.Status.ID ||
		d.TrackerID != d.Base.Tracker.ID ||
		d.PriorityID != d.Base.Priority.ID ||
		d.AssignedToID != d.Base.Assignee.ID ||
		d.VersionID != d.Base.Version.ID ||
		d.CategoryID != d.Base.Category.ID ||
		d.Progress != d.Base.Progress ||
		strings.TrimSpace(d.Start) != d.Base.Start ||
		strings.TrimSpace(d.Due) != d.Base.Due ||
		strings.TrimSpace(d.Notes) != "" ||
		len(d.Attachments) > 0 {
		return true
	}
	baseParent := ""
	if d.Base.Parent.ID > 0 {
		baseParent = strconv.Itoa(d.Base.Parent.ID)
	}
	if strings.TrimSpace(d.ParentID) != baseParent {
		return true
	}
	baseEst := ""
	if d.Base.Estimate != nil {
		baseEst = strconv.FormatFloat(*d.Base.Estimate, 'f', -1, 64)
	}
	if strings.TrimSpace(d.Estimate) != baseEst {
		return true
	}
	for _, cf := range d.CustomFields {
		if cf.ID > 0 && strings.TrimSpace(cf.Value) != strings.TrimSpace(cf.OrigValue) {
			return true
		}
	}
	return false
}

func (m *Model) CloseIssueEdit(issueID int) {
	d := m.EditDrafts[issueID]
	if d == nil || d.Submitting {
		return
	}
	delete(m.EditDrafts, issueID)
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

func (m *Model) AddEditBytes(issueID int, filename string, data []byte) {
	if issueID <= 0 || m.client == nil || len(data) == 0 {
		return
	}
	d := m.EditDraft(issueID)
	d.Err = ""
	m.uploadSeq++
	id := m.uploadSeq
	copied := slices.Clone(data)
	var prev []byte
	if isImageFilename(filename) && len(copied) <= 12<<20 {
		prev = copied
	}
	d.Attachments = append(d.Attachments, DraftAttachment{
		ID:          id,
		Filename:    filename,
		Size:        int64(len(copied)),
		Uploading:   true,
		PreviewData: prev,
	})
	m.startUploadBytesFor(func() *[]DraftAttachment {
		cur := m.EditDrafts[issueID]
		if cur == nil {
			return nil
		}
		return &cur.Attachments
	}, id, filename, copied)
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
	att := &d.Attachments[idx]
	att.Uploading = true
	att.Err = ""
	att.Token = ""
	getter := func() *[]DraftAttachment {
		cur := m.EditDrafts[issueID]
		if cur == nil {
			return nil
		}
		return &cur.Attachments
	}
	if att.Path != "" {
		m.startUploadFor(getter, id, att.Path)
	} else {
		m.startUploadBytesFor(getter, id, att.Filename, att.PreviewData)
	}
}

func BuildIssuePatch(d *IssueEditDraft) (r.IssuePatch, bool, error) {
	var p r.IssuePatch
	changed := false

	subj := strings.TrimSpace(d.Subject)
	if subj == "" {
		return p, false, errors.New("请填写主题")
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
	if (len(d.Base.Allowed) > 0 || len(d.AllowedStatuses) > 0) && d.StatusID > 0 && d.StatusID != d.Base.Status.ID {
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
	parentRaw := strings.TrimSpace(d.ParentID)
	parentVal := 0
	if parentRaw != "" {
		parsed, err := strconv.Atoi(strings.TrimPrefix(parentRaw, "#"))
		if err != nil || parsed <= 0 {
			return p, false, errors.New("父任务编号应为正整数")
		}
		parentVal = parsed
	}
	if parentVal != d.Base.Parent.ID {
		v := parentVal
		p.ParentID = &v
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
				return p, false, errors.New("计划完成日期格式应为 YYYY-MM-DD")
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
		est, err := parseHoursAllowZero(estRaw, true)
		if err != nil {
			return p, false, err
		}
		if d.Base.Estimate == nil || math.Abs(est-*d.Base.Estimate) > 1e-6 {
			p.Estimate = &est
			changed = true
		}
	}
	for _, cf := range d.CustomFields {
		if cf.ID <= 0 {
			continue
		}
		if strings.TrimSpace(cf.Value) != strings.TrimSpace(cf.OrigValue) {
			if p.CustomFields == nil {
				p.CustomFields = make(map[int]any)
			}
			p.CustomFields[cf.ID] = parseFieldInputValue(cf)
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
			*cur = IssueEditDraft{DescMode: "edit", NotesMode: "edit"}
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
	var scPtr *r.IssuePageMeta
	if sc, ok := m.IssueSchemas[issueID]; ok {
		scPtr = &sc
	}
	resetEditFields(d, d.Conflict.Issue, m.Catalog.CustomFields, scPtr)
	d.Notes = ""
	d.PrivateNotes = false
	d.Attachments = nil
	m.ReloadTab(fmt.Sprintf("issue:%d", issueID))
}
