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
	PreviewData []byte
}

func isImageFilename(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	default:
		return false
	}
}

// LocalImages returns preview image bytes from draft attachments keyed by filename
// together with a stable content signature so caches invalidate on replacement.
func LocalImages(list []DraftAttachment) (map[string][]byte, int) {
	var out map[string][]byte
	sig := 0
	for _, a := range list {
		if len(a.PreviewData) > 0 && a.Filename != "" {
			if out == nil {
				out = make(map[string][]byte)
			}
			out[a.Filename] = a.PreviewData
			sig = sig*31 + int(a.ID)*17 + len(a.PreviewData)
			if sig == 0 {
				sig = len(a.PreviewData)
			}
		}
	}
	return out, sig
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

// ── 动态自定义字段 ─────────────────────────────────────────────────────────────

type CustomFieldInput struct {
	ID             int
	Name           string
	Format         string
	PossibleValues []string
	Options        []r.CustomFieldOption
	Required       bool
	Multiple       bool
	Value          string
	OrigValue      string
}

func formatFieldValue(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case []any:
		parts := make([]string, 0, len(x))
		for _, el := range x {
			if s := strings.TrimSpace(fmt.Sprint(el)); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	case []string:
		return strings.Join(x, ", ")
	default:
		return fmt.Sprint(x)
	}
}

func parseFieldInputValue(f CustomFieldInput) any {
	raw := strings.TrimSpace(f.Value)
	if !f.Multiple {
		return raw
	}
	if raw == "" {
		return []string{}
	}
	normalized := strings.NewReplacer("、", ",", "\n", ",", "，", ",").Replace(raw)
	var out []string
	for _, part := range strings.Split(normalized, ",") {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func buildCustomFieldInputs(refs []r.Ref, defs map[int]r.CustomFieldDef) []CustomFieldInput {
	out := make([]CustomFieldInput, 0, len(refs))
	for _, f := range refs {
		if f.ID <= 0 && strings.TrimSpace(f.Name) == "" {
			continue
		}
		val := formatFieldValue(f.Value)
		item := CustomFieldInput{
			ID:        f.ID,
			Name:      f.Name,
			Multiple:  f.Multiple,
			Value:     val,
			OrigValue: val,
		}
		if def, ok := defs[f.ID]; ok {
			if item.Name == "" {
				item.Name = def.Name
			}
			item.Format = def.Format
			item.PossibleValues = slices.Clone(def.PossibleValues)
			item.Options = slices.Clone(def.Options)
			item.Required = def.Required
			if def.Multiple {
				item.Multiple = true
			}
		}
		out = append(out, item)
	}
	return out
}

// ── 附件上传（本地路径 & 剪贴板内存字节） ─────────────────────────────────────────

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
		var previewBytes []byte
		if isImageFilename(filePath) && len(data) > 0 && len(data) <= 12<<20 {
			previewBytes = data
			// 先回填本地预览字节，不等网络上传完成即可在编辑预览中显示
			size := info.Size()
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
				if list[idx].Size == 0 {
					list[idx].Size = size
				}
				list[idx].PreviewData = previewBytes
			})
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
			if len(previewBytes) > 0 {
				list[idx].PreviewData = previewBytes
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

func (m *Model) startUploadBytesFor(attachments func() *[]DraftAttachment, id uint64, filename string, data []byte) {
	c := m.client
	if c == nil {
		return
	}
	post := m.post
	ctx := m.ctx
	go func() {
		var err error
		if len(data) == 0 {
			err = errors.New("剪贴板内容为空")
		} else if len(data) > r.MaxUploadBytes {
			err = errors.New("附件超过 50 MiB 上限")
		}
		var tok r.UploadToken
		if err == nil {
			tok, err = c.UploadAttachment(ctx, filename, data)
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
	Mode        string // "edit", "preview", "split"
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
		d = &CommentDraft{Mode: "edit"}
		m.CommentDrafts[issueID] = d
	} else if d.Mode == "" {
		d.Mode = "edit"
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
	if d.Mode == "preview" {
		d.Mode = "edit"
	}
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

func (m *Model) AddCommentBytes(issueID int, filename string, data []byte) {
	if issueID <= 0 || m.client == nil || len(data) == 0 {
		return
	}
	d := m.CommentDraft(issueID)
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
		cur := m.CommentDrafts[issueID]
		if cur == nil {
			return nil
		}
		return &cur.Attachments
	}, id, filename, copied)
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
	att := &d.Attachments[idx]
	att.Uploading = true
	att.Err = ""
	att.Token = ""
	getter := func() *[]DraftAttachment {
		cur := m.CommentDrafts[issueID]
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

func (m *Model) ClearCommentDraft(issueID int) {
	d := m.CommentDrafts[issueID]
	if d == nil || d.Submitting {
		return
	}
	*d = CommentDraft{Mode: "edit"}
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
			*cur = CommentDraft{Mode: "edit"}
			m.Message = "评论已发送"
			m.ReloadTab(fmt.Sprintf("issue:%d", issueID))
		})
	}()
}

// ── 工单编辑草稿（Diff + 并发冲突检测 + 动态自定义字段） ─────────────────────────

type IssueEditDraft struct {
	Open         bool
	Base         r.Issue
	Subject      string
	Description  string
	StatusID     int
	TrackerID    int
	PriorityID   int
	AssignedToID int
	AssigneeName string
	VersionID    int
	CategoryID   int
	ParentID     string
	Progress     int
	Start        string
	Due          string
	Estimate     string
	CustomFields []CustomFieldInput
	Notes        string
	PrivateNotes bool
	DescMode     string
	NotesMode    string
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

func resetEditFields(d *IssueEditDraft, issue r.Issue, cfDefs map[int]r.CustomFieldDef) {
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
	d.CustomFields = buildCustomFieldInputs(issue.Fields, cfDefs)
	d.Err = ""
	d.Conflict = nil
}

func (m *Model) OpenIssueEdit(issue r.Issue) {
	if issue.ID <= 0 {
		return
	}
	d := m.EditDraft(issue.ID)
	if !d.Open && d.Base.ID != issue.ID {
		*d = IssueEditDraft{Open: true, DescMode: "edit", NotesMode: "edit"}
		resetEditFields(d, issue, m.Catalog.CustomFields)
	} else {
		d.Open = true
		if len(d.CustomFields) == 0 && len(issue.Fields) > 0 {
			d.CustomFields = buildCustomFieldInputs(issue.Fields, m.Catalog.CustomFields)
		}
	}
	if issue.Project.ID > 0 {
		m.LoadProjectOptions(issue.Project.ID)
	}
}

func (m *Model) HideIssueEdit(issueID int) {
	d := m.EditDrafts[issueID]
	if d == nil {
		return
	}
	d.Open = false
}

func (m *Model) CloseIssueEdit(issueID int) {
	d := m.EditDrafts[issueID]
	if d == nil || d.Submitting {
		return
	}
	*d = IssueEditDraft{DescMode: "edit", NotesMode: "edit"}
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
	resetEditFields(d, d.Conflict.Issue, m.Catalog.CustomFields)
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

// ── 新建工单 / 建子任务草稿（精确动态自定义字段） ────────────────────────────────

type NewIssueDraft struct {
	Open            bool
	ParentID        int
	ParentText      string
	ParentTitle     string
	ProjectID       int
	TrackerID       int
	StatusID        int
	PriorityID      int
	Subject         string
	Description     string
	DescMode        string
	AssignedToID    int
	VersionID       int
	CategoryID      int
	Progress        int
	Start           string
	Due             string
	Estimate        string
	CustomFields    []CustomFieldInput
	CustomFieldsKey string
	Private         bool
	Attachments     []DraftAttachment
	Submitting      bool
	Err             string
}

func (d *NewIssueDraft) Uploading() bool {
	if d == nil {
		return false
	}
	return hasUploading(d.Attachments)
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
		if d.TrackerID > 0 {
			m.LoadTrackerFields(d.ProjectID, d.TrackerID)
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
	d.AssignedToID = 0
	d.VersionID = 0
	d.CategoryID = 0
	d.CustomFieldsKey = ""
	if projectID > 0 {
		m.LoadProjectOptions(projectID)
		if d.TrackerID > 0 {
			m.LoadTrackerFields(projectID, d.TrackerID)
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
	if d.ProjectID > 0 && trackerID > 0 {
		m.LoadTrackerFields(d.ProjectID, trackerID)
	}
	m.SyncNewIssueCustomFields()
}

func (m *Model) SyncNewIssueCustomFields() {
	d := m.NewIssue
	if d == nil || d.ProjectID <= 0 || d.TrackerID <= 0 {
		return
	}
	key := m.TrackerFieldKey(d.ProjectID, d.TrackerID)
	var refs []r.Ref
	sourceTag := ""
	if tf, loaded := m.TrackerFields[key]; loaded && len(tf) > 0 {
		refs = tf
		sourceTag = key + ":tracker:" + strconv.Itoa(len(tf))
	} else if m.ProjectCatalogID == d.ProjectID && len(m.ProjectCatalog.CustomFields) > 0 {
		refs = m.ProjectCatalog.CustomFields
		sourceTag = key + ":project:" + strconv.Itoa(len(refs))
	} else {
		m.LoadTrackerFields(d.ProjectID, d.TrackerID)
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
	next := buildCustomFieldInputs(refs, m.Catalog.CustomFields)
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

// ── 检查列表勾选与相关问题新增 ──────────────────────────────────────────────────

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
	prevIdx := -1
	prevDone := false
	for i := range tab.Issue.Checklists {
		if tab.Issue.Checklists[i].ID == itemID {
			prevIdx = i
			prevDone = tab.Issue.Checklists[i].Done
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
		err := c.ToggleChecklistItem(ctx, issueID, itemID, done)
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
				if cur := m.findTab(fmt.Sprintf("issue:%d", issueID)); cur != nil {
					for i := range cur.Issue.Checklists {
						if cur.Issue.Checklists[i].ID == itemID {
							cur.Issue.Checklists[i].Done = prevDone
							break
						}
					}
				}
				m.Message = "更新检查项失败：" + err.Error()
			}
		})
	}()
}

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
