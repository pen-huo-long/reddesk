package workbench

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	r "reddesk/internal/redmine"
)

// ── 新建工单 / 建子任务草稿（精确动态自定义字段） ────────────────────────────────

type NewIssueDraft struct {
	Open             bool
	ParentID         int
	ParentText       string
	ParentTitle      string
	ProjectID        int
	TrackerID        int
	StatusID         int
	StatusUserEdited bool
	PriorityID       int
	Subject          string
	Description      string
	DescMode         string
	AssignedToID     int
	VersionID        int
	CategoryID       int
	Progress         int
	Start            string
	Due              string
	Estimate         string
	CustomFields     []CustomFieldInput
	CustomFieldsKey  string
	AllowedStatuses  []r.Ref
	CoreFields       map[string]bool
	RequiredCore     map[string]bool
	Private          bool
	Attachments      []DraftAttachment
	Submitting       bool
	Err              string
}

func (d *NewIssueDraft) Uploading() bool {
	if d == nil {
		return false
	}
	return hasUploading(d.Attachments)
}

// DefaultNewProjectID 按“上次新建 → 待办高频项目（优先一级）→ 当前工单项目 → 首个一级项目”推断默认项目，
// 不在代码中硬编码任何真实项目名。
func (m *Model) DefaultNewProjectID() int {
	findByID := func(id int) bool {
		if id <= 0 {
			return false
		}
		for _, p := range m.Catalog.Projects {
			if p.ID == id {
				return true
			}
		}
		return false
	}
	if findByID(m.LastNewProjectID) {
		return m.LastNewProjectID
	}
	if len(m.Catalog.Projects) > 0 {
		counts := make(map[string]int)
		for _, ws := range m.WidgetStates {
			if ws == nil {
				continue
			}
			for _, row := range ws.Rows {
				if name := strings.TrimSpace(row.Project); name != "" {
					counts[name]++
				}
			}
		}
		bestID, bestCount, bestRoot := 0, 0, false
		for _, p := range m.Catalog.Projects {
			cnt := counts[strings.TrimSpace(p.Name)]
			if cnt <= 0 {
				continue
			}
			isRoot := p.Parent == nil || p.Parent.ID <= 0
			if cnt > bestCount || (cnt == bestCount && isRoot && !bestRoot) {
				bestID = p.ID
				bestCount = cnt
				bestRoot = isRoot
			}
		}
		if bestID > 0 {
			return bestID
		}
	}
	if t := m.ActiveTab(); t != nil && t.Issue.Project.ID > 0 && findByID(t.Issue.Project.ID) {
		return t.Issue.Project.ID
	}
	for _, p := range m.Catalog.Projects {
		if p.Parent == nil || p.Parent.ID <= 0 {
			return p.ID
		}
	}
	if len(m.Catalog.Projects) > 0 {
		return m.Catalog.Projects[0].ID
	}
	return 0
}

func pickDefaultNewStatusID(list []r.Ref) int {
	for _, st := range list {
		lower := strings.ToLower(strings.TrimSpace(st.Name))
		if lower == "new" || lower == "新建" {
			return st.ID
		}
	}
	if len(list) > 0 {
		return list[0].ID
	}
	return 0
}

func (m *Model) DefaultNewStatusID() int {
	return pickDefaultNewStatusID(m.Catalog.Statuses)
}

func (m *Model) defaultNewStatusID() int {
	return m.DefaultNewStatusID()
}

func (m *Model) DefaultNewPriorityID() int {
	for _, pr := range m.Catalog.Priorities {
		lower := strings.ToLower(strings.TrimSpace(pr.Name))
		if lower == "normal" || lower == "普通" {
			return pr.ID
		}
	}
	if len(m.Catalog.Priorities) > 0 {
		return m.Catalog.Priorities[0].ID
	}
	return 0
}

func (m *Model) OpenNewIssue(parent *r.Issue) {
	d := &NewIssueDraft{Open: true, DescMode: "edit"}
	if parent != nil && parent.ID > 0 {
		d.ParentID = parent.ID
		d.ParentText = strconv.Itoa(parent.ID)
		d.ParentTitle = parent.Subject
		d.ProjectID = parent.Project.ID
		d.VersionID = parent.Version.ID
		d.CategoryID = parent.Category.ID
	}
	if d.ProjectID == 0 {
		d.ProjectID = m.DefaultNewProjectID()
	}
	if d.TrackerID == 0 && len(m.Catalog.Trackers) > 0 {
		d.TrackerID = m.Catalog.Trackers[0].ID
	}
	d.StatusID = m.DefaultNewStatusID()
	d.PriorityID = m.DefaultNewPriorityID()
	m.NewIssue = d
	if d.ProjectID > 0 {
		m.LoadProjectOptions(d.ProjectID)
		if d.TrackerID > 0 {
			m.LoadTrackerSchema(d.ProjectID, d.TrackerID, d.StatusID)
		}
	}
	m.SyncNewIssueCustomFields()
}

func (m *Model) SetNewIssueProject(projectID int) {
	d := m.NewIssue
	if d == nil || projectID == d.ProjectID {
		return
	}
	d.ProjectID = projectID
	if projectID > 0 {
		m.LastNewProjectID = projectID
	}
	d.AssignedToID = 0
	d.VersionID = 0
	d.CategoryID = 0
	d.CustomFieldsKey = ""
	d.AllowedStatuses = nil
	d.CoreFields = nil
	d.RequiredCore = nil
	if !d.StatusUserEdited {
		d.StatusID = m.DefaultNewStatusID()
	}
	if projectID > 0 {
		m.LoadProjectOptions(projectID)
		if d.TrackerID > 0 {
			m.LoadTrackerSchema(projectID, d.TrackerID, d.StatusID)
		}
	}
}

func (m *Model) SetNewIssueTracker(trackerID int) {
	d := m.NewIssue
	if d == nil || trackerID == d.TrackerID {
		return
	}
	d.TrackerID = trackerID
	d.CustomFieldsKey = ""
	d.AllowedStatuses = nil
	d.CoreFields = nil
	d.RequiredCore = nil
	if !d.StatusUserEdited {
		d.StatusID = m.DefaultNewStatusID()
	}
	if d.ProjectID > 0 && trackerID > 0 {
		m.LoadTrackerSchema(d.ProjectID, trackerID, m.defaultNewStatusID())
	}
	m.SyncNewIssueCustomFields()
}

func (m *Model) SyncNewIssueCustomFields() {
	d := m.NewIssue
	if d == nil || d.ProjectID <= 0 || d.TrackerID <= 0 {
		return
	}
	key := m.TrackerFieldKey(d.ProjectID, d.TrackerID)
	defStatus := m.defaultNewStatusID()
	var scPtr *r.IssuePageMeta
	scKey := ""
	if defStatus > 0 {
		ek := m.trackerSchemaKey(d.ProjectID, d.TrackerID, defStatus)
		if sc, ok := m.TrackerSchemas[ek]; ok && (len(sc.CustomFields) > 0 || len(sc.CoreFields) > 0 || len(sc.AllowedStatuses) > 0) {
			scPtr = &sc
			scKey = ek
		}
	}
	if scPtr == nil {
		if sc, ok := m.TrackerSchemas[key]; ok && (len(sc.CustomFields) > 0 || len(sc.CoreFields) > 0 || len(sc.AllowedStatuses) > 0) {
			scPtr = &sc
			scKey = key
		}
	}
	if scPtr != nil {
		if len(scPtr.CoreFields) > 0 {
			d.CoreFields = scPtr.CoreFields
		}
		if len(scPtr.RequiredCore) > 0 {
			d.RequiredCore = scPtr.RequiredCore
		}
		if len(scPtr.AllowedStatuses) > 0 {
			d.AllowedStatuses = slices.Clone(scPtr.AllowedStatuses)
			if !d.StatusUserEdited || !slices.ContainsFunc(d.AllowedStatuses, func(st r.Ref) bool { return st.ID == d.StatusID }) {
				d.StatusID = pickDefaultNewStatusID(d.AllowedStatuses)
			}
		}
	}
	if d.StatusID == 0 {
		d.StatusID = m.DefaultNewStatusID()
	}
	if d.PriorityID == 0 {
		d.PriorityID = m.DefaultNewPriorityID()
	}
	var refs []r.Ref
	sourceTag := ""
	if tf, loaded := m.TrackerFields[key]; loaded && len(tf) > 0 {
		refs = tf
		sourceTag = key + ":tracker:" + scKey + ":" + strconv.Itoa(len(tf))
	} else if m.ProjectCatalogID == d.ProjectID && len(m.ProjectCatalog.CustomFields) > 0 {
		refs = m.ProjectCatalog.CustomFields
		sourceTag = key + ":project:" + scKey + ":" + strconv.Itoa(len(refs))
	} else {
		m.LoadTrackerSchema(d.ProjectID, d.TrackerID, defStatus)
		return
	}
	if d.CustomFieldsKey == sourceTag {
		return
	}
	prev := make(map[int]string, len(d.CustomFields))
	for _, old := range d.CustomFields {
		if old.ID > 0 && old.Value != "" {
			prev[old.ID] = old.Value
		}
	}
	next := buildCustomFieldInputs(refs, m.Catalog.CustomFields, scPtr)
	for i := range next {
		if v, ok := prev[next[i].ID]; ok {
			next[i].Value = v
		}
	}
	d.CustomFields = next
	d.CustomFieldsKey = sourceTag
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

func (m *Model) AddNewIssueBytes(filename string, data []byte) {
	d := m.NewIssue
	if d == nil || m.client == nil || len(data) == 0 {
		return
	}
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
		if m.NewIssue == nil {
			return nil
		}
		return &m.NewIssue.Attachments
	}, id, filename, copied)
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
	att := &d.Attachments[idx]
	att.Uploading = true
	att.Err = ""
	att.Token = ""
	getter := func() *[]DraftAttachment {
		if m.NewIssue == nil {
			return nil
		}
		return &m.NewIssue.Attachments
	}
	if att.Path != "" {
		m.startUploadFor(getter, id, att.Path)
	} else {
		m.startUploadBytesFor(getter, id, att.Filename, att.PreviewData)
	}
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
		d.Err = "请填写主题"
		return
	}
	parentID := 0
	if raw := strings.TrimSpace(d.ParentText); raw != "" {
		parsed, err := strconv.Atoi(strings.TrimPrefix(raw, "#"))
		if err != nil || parsed <= 0 {
			d.Err = "父任务编号应为正整数"
			return
		}
		parentID = parsed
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
			d.Err = "计划完成日期格式应为 YYYY-MM-DD"
			return
		}
	}
	var estPtr *float64
	if estRaw := strings.TrimSpace(d.Estimate); estRaw != "" {
		val, err := parseHoursAllowZero(estRaw, true)
		if err != nil {
			d.Err = err.Error()
			return
		}
		estPtr = &val
	}
	var cfMap map[int]any
	for _, cf := range d.CustomFields {
		if cf.ID > 0 && strings.TrimSpace(cf.Value) != "" {
			if cfMap == nil {
				cfMap = make(map[int]any)
			}
			cfMap[cf.ID] = parseFieldInputValue(cf)
		}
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
		ParentID:     parentID,
		Start:        start,
		Due:          due,
		Estimate:     estPtr,
		Progress:     &prog,
		Private:      d.Private,
		CustomFields: cfMap,
		Uploads:      uploads,
	}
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
			m.LastNewProjectID = req.ProjectID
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
