package redmine

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
)

const MaxUploadBytes = 50 << 20

type ValidationError struct {
	Errors []string
}

func (e *ValidationError) Error() string {
	if len(e.Errors) == 0 {
		return "输入内容未通过服务器校验"
	}
	return "提交校验失败：" + strings.Join(e.Errors, "；")
}

type ConflictError struct {
	Issue           Issue
	ExpectedUpdated string
	ActualUpdated   string
}

func (e *ConflictError) Error() string {
	return "工单已被其他人更新，请核对最新内容后再提交"
}

type UploadToken struct {
	Token       string `json:"token"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type,omitempty"`
}

type IssuePatch struct {
	Subject       *string
	Description   *string
	StatusID      *int
	PriorityID    *int
	TrackerID     *int
	AssignedToID  *int // 0 表示清空
	VersionID     *int // 0 表示清空
	CategoryID    *int // 0 表示清空
	ParentID      *int // 0 表示清空
	Progress      *int
	Start         *string
	Due           *string
	Estimate      *float64
	ClearEstimate bool
	CustomFields  map[int]any
	Notes         string
	PrivateNotes  bool
	Uploads       []UploadToken
}

type CreateIssueRequest struct {
	ProjectID    int
	TrackerID    int
	StatusID     int
	PriorityID   int
	Subject      string
	Description  string
	AssignedToID int
	VersionID    int
	CategoryID   int
	ParentID     int
	Start        string
	Due          string
	Estimate     *float64
	Progress     *int
	Private      bool
	CustomFields map[int]any
	Uploads      []UploadToken
}

type CreateTimeEntryRequest struct {
	IssueID    int
	ProjectID  int
	SpentOn    string
	Hours      float64
	ActivityID int
	Comments   string
}

type UpdateTimeEntryRequest struct {
	ID         int
	IssueID    int
	ProjectID  int
	SpentOn    string
	Hours      float64
	ActivityID int
	Comments   string
}

type UpdateWikiRequest struct {
	Project  string
	Title    string
	Text     string
	Comments string
	Version  int
	Uploads  []UploadToken
}

// UpdateWiki 更新指定项目的 Wiki 页面正文，带 version 时触发乐观锁冲突检测。
func (c *Client) UpdateWiki(ctx context.Context, req UpdateWikiRequest) error {
	proj := strings.TrimSpace(req.Project)
	title := strings.TrimSpace(req.Title)
	if proj == "" || title == "" || strings.ContainsAny(proj, "/\\") || proj == ".." || strings.ContainsAny(title, "/\\") || title == ".." {
		return errors.New("无效 Wiki 路径")
	}
	page := map[string]any{
		"text": req.Text,
	}
	if comments := strings.TrimSpace(req.Comments); comments != "" {
		page["comments"] = comments
	}
	if req.Version > 0 {
		page["version"] = req.Version
	}
	if up := uploadsPayload(req.Uploads); len(up) > 0 {
		page["uploads"] = up
	}
	err := c.doJSON(ctx, http.MethodPut, "projects/"+url.PathEscape(proj)+"/wiki/"+url.PathEscape(title)+".json", map[string]any{"wiki_page": page}, nil)
	if errors.Is(err, Status(http.StatusConflict)) {
		return errors.New("Wiki 已被其他人修改，请刷新后重试")
	}
	return err
}

func (c *Client) mapTransportErr(ctx context.Context, e error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var cert x509.UnknownAuthorityError
	if errors.As(e, &cert) {
		return errors.New("服务器证书不受信任")
	}
	if errors.Is(e, context.DeadlineExceeded) {
		return errors.New("请求超时，请重试")
	}
	return errors.New("无法连接，请检查网络、地址或证书")
}

func (c *Client) doJSON(ctx context.Context, method, path string, payload any, out any) error {
	u := c.base.JoinPath(path)
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return errors.New("无法序列化请求数据")
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return errors.New("无效请求")
	}
	req.Header.Set("X-Redmine-API-Key", c.key)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return c.mapTransportErr(ctx, err)
	}
	defer res.Body.Close()

	const limit = 24 << 20
	if res.StatusCode == http.StatusUnprocessableEntity {
		b, _ := io.ReadAll(io.LimitReader(res.Body, limit))
		var d struct {
			Errors []string `json:"errors"`
		}
		_ = json.Unmarshal(b, &d)
		return &ValidationError{Errors: d.Errors}
	}
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusNoContent {
		return Status(res.StatusCode)
	}
	if res.StatusCode == http.StatusNoContent || out == nil {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(b) > limit {
		return errors.New("读取失败或响应超过 24 MiB")
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return errors.New("响应不是预期的 JSON，请检查实例地址及 API 权限")
	}
	return nil
}

func detectContentType(filename string, data []byte) string {
	if ext := filepath.Ext(filename); ext != "" {
		if mt := mime.TypeByExtension(ext); mt != "" {
			return mt
		}
	}
	if len(data) > 0 {
		if mt := http.DetectContentType(data); mt != "" {
			return mt
		}
	}
	return "application/octet-stream"
}

func uploadsPayload(uploads []UploadToken) []map[string]string {
	out := make([]map[string]string, 0, len(uploads))
	for _, u := range uploads {
		if strings.TrimSpace(u.Token) == "" {
			continue
		}
		item := map[string]string{
			"token":    u.Token,
			"filename": u.Filename,
		}
		if u.ContentType != "" {
			item["content_type"] = u.ContentType
		}
		out = append(out, item)
	}
	return out
}

func (c *Client) UploadAttachment(ctx context.Context, filename string, data []byte) (UploadToken, error) {
	filename = strings.TrimSpace(filepath.Base(filename))
	if filename == "" || filename == "." || filename == ".." {
		return UploadToken{}, errors.New("文件名无效")
	}
	if len(data) > MaxUploadBytes {
		return UploadToken{}, errors.New("附件超过 50 MiB 上限")
	}
	u := c.base.JoinPath("uploads.json")
	u.RawQuery = url.Values{"filename": {filename}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(data))
	if err != nil {
		return UploadToken{}, errors.New("无效上传请求")
	}
	req.Header.Set("X-Redmine-API-Key", c.key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/octet-stream")
	res, err := c.http.Do(req)
	if err != nil {
		return UploadToken{}, c.mapTransportErr(ctx, err)
	}
	defer res.Body.Close()

	const limit = 4 << 20
	if res.StatusCode == http.StatusUnprocessableEntity {
		b, _ := io.ReadAll(io.LimitReader(res.Body, limit))
		var d struct {
			Errors []string `json:"errors"`
		}
		_ = json.Unmarshal(b, &d)
		return UploadToken{}, &ValidationError{Errors: d.Errors}
	}
	if res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusOK {
		return UploadToken{}, Status(res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(b) > limit {
		return UploadToken{}, errors.New("读取上传响应失败")
	}
	var d struct {
		Upload struct {
			Token string `json:"token"`
		} `json:"upload"`
	}
	if err := json.Unmarshal(b, &d); err != nil || strings.TrimSpace(d.Upload.Token) == "" {
		return UploadToken{}, errors.New("服务器未返回有效的上传令牌")
	}
	return UploadToken{
		Token:       d.Upload.Token,
		Filename:    filename,
		ContentType: detectContentType(filename, data),
	}, nil
}

func (c *Client) AddComment(ctx context.Context, issueID int, notes string, privateNotes bool, uploads []UploadToken) error {
	if issueID <= 0 {
		return errors.New("无效工单编号")
	}
	up := uploadsPayload(uploads)
	if strings.TrimSpace(notes) == "" && len(up) == 0 {
		return errors.New("请输入评论内容或添加附件")
	}
	issue := map[string]any{}
	if strings.TrimSpace(notes) != "" {
		issue["notes"] = notes
	}
	if privateNotes {
		issue["private_notes"] = true
	}
	if len(up) > 0 {
		issue["uploads"] = up
	}
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("issues/%d.json", issueID), map[string]any{"issue": issue}, nil)
}

func (c *Client) UpdateIssue(ctx context.Context, issueID int, expectedUpdated string, patch IssuePatch) error {
	if issueID <= 0 {
		return errors.New("无效工单编号")
	}
	if strings.TrimSpace(expectedUpdated) == "" {
		return errors.New("缺少工单更新时间，请刷新详情后重试")
	}
	// Avoid fetching journals, attachments and related issues on every save.
	var snapshot struct {
		Issue struct {
			ID      int
			Updated string `json:"updated_on"`
		}
	}
	if err := c.get(ctx, fmt.Sprintf("issues/%d.json", issueID), nil, &snapshot); err != nil {
		return err
	}
	if snapshot.Issue.ID != issueID || strings.TrimSpace(snapshot.Issue.Updated) == "" {
		return errors.New("无法确认工单版本，请刷新详情后重试")
	}
	if snapshot.Issue.Updated != expectedUpdated {
		latest, err := c.Issue(ctx, issueID)
		if err != nil {
			return err
		}
		if strings.TrimSpace(latest.Updated) == "" {
			return errors.New("无法确认工单版本，请刷新详情后重试")
		}
		return &ConflictError{Issue: latest, ExpectedUpdated: expectedUpdated, ActualUpdated: latest.Updated}
	}
	issue := map[string]any{}
	if patch.Subject != nil {
		issue["subject"] = *patch.Subject
	}
	if patch.Description != nil {
		issue["description"] = *patch.Description
	}
	if patch.StatusID != nil && *patch.StatusID > 0 {
		issue["status_id"] = *patch.StatusID
	}
	if patch.PriorityID != nil && *patch.PriorityID > 0 {
		issue["priority_id"] = *patch.PriorityID
	}
	if patch.TrackerID != nil && *patch.TrackerID > 0 {
		issue["tracker_id"] = *patch.TrackerID
	}
	if patch.AssignedToID != nil {
		if *patch.AssignedToID > 0 {
			issue["assigned_to_id"] = *patch.AssignedToID
		} else {
			issue["assigned_to_id"] = ""
		}
	}
	if patch.VersionID != nil {
		if *patch.VersionID > 0 {
			issue["fixed_version_id"] = *patch.VersionID
		} else {
			issue["fixed_version_id"] = ""
		}
	}
	if patch.CategoryID != nil {
		if *patch.CategoryID > 0 {
			issue["category_id"] = *patch.CategoryID
		} else {
			issue["category_id"] = ""
		}
	}
	if patch.ParentID != nil {
		if *patch.ParentID > 0 {
			issue["parent_issue_id"] = *patch.ParentID
		} else {
			issue["parent_issue_id"] = ""
		}
	}
	if cf := customFieldsPayload(patch.CustomFields); len(cf) > 0 {
		issue["custom_fields"] = cf
	}
	if patch.Progress != nil {
		issue["done_ratio"] = *patch.Progress
	}
	if patch.Start != nil {
		issue["start_date"] = *patch.Start
	}
	if patch.Due != nil {
		issue["due_date"] = *patch.Due
	}
	if patch.ClearEstimate {
		issue["estimated_hours"] = ""
	} else if patch.Estimate != nil {
		issue["estimated_hours"] = *patch.Estimate
	}
	if strings.TrimSpace(patch.Notes) != "" {
		issue["notes"] = patch.Notes
	}
	if patch.PrivateNotes {
		issue["private_notes"] = true
	}
	if up := uploadsPayload(patch.Uploads); len(up) > 0 {
		issue["uploads"] = up
	}
	if len(issue) == 0 {
		return errors.New("没有需要保存的变更")
	}
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("issues/%d.json", issueID), map[string]any{"issue": issue}, nil)
}

func (c *Client) CreateIssue(ctx context.Context, req CreateIssueRequest) (Issue, error) {
	if req.ProjectID <= 0 {
		return Issue{}, errors.New("请选择项目")
	}
	subject := strings.TrimSpace(req.Subject)
	if subject == "" {
		return Issue{}, errors.New("请填写工单标题")
	}
	issue := map[string]any{
		"project_id": req.ProjectID,
		"subject":    subject,
	}
	if req.TrackerID > 0 {
		issue["tracker_id"] = req.TrackerID
	}
	if req.StatusID > 0 {
		issue["status_id"] = req.StatusID
	}
	if req.PriorityID > 0 {
		issue["priority_id"] = req.PriorityID
	}
	if req.Description != "" {
		issue["description"] = req.Description
	}
	if req.AssignedToID > 0 {
		issue["assigned_to_id"] = req.AssignedToID
	}
	if req.VersionID > 0 {
		issue["fixed_version_id"] = req.VersionID
	}
	if req.CategoryID > 0 {
		issue["category_id"] = req.CategoryID
	}
	if req.ParentID > 0 {
		issue["parent_issue_id"] = req.ParentID
	}
	if strings.TrimSpace(req.Start) != "" {
		issue["start_date"] = strings.TrimSpace(req.Start)
	}
	if strings.TrimSpace(req.Due) != "" {
		issue["due_date"] = strings.TrimSpace(req.Due)
	}
	if req.Estimate != nil {
		issue["estimated_hours"] = *req.Estimate
	}
	if req.Progress != nil {
		issue["done_ratio"] = *req.Progress
	}
	if req.Private {
		issue["is_private"] = true
	}
	if cf := customFieldsPayload(req.CustomFields); len(cf) > 0 {
		issue["custom_fields"] = cf
	}
	if up := uploadsPayload(req.Uploads); len(up) > 0 {
		issue["uploads"] = up
	}
	var d struct {
		Issue Issue `json:"issue"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "issues.json", map[string]any{"issue": issue}, &d); err != nil {
		return Issue{}, err
	}
	return d.Issue, nil
}

func customFieldsPayload(fields map[int]any) []map[string]any {
	if len(fields) == 0 {
		return nil
	}
	ids := make([]int, 0, len(fields))
	for id := range fields {
		if id > 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	out := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		out = append(out, map[string]any{
			"id":    id,
			"value": fields[id],
		})
	}
	return out
}

func (c *Client) CreateTimeEntry(ctx context.Context, req CreateTimeEntryRequest) (TimeEntry, error) {
	if req.IssueID <= 0 && req.ProjectID <= 0 {
		return TimeEntry{}, errors.New("请指定工单或项目")
	}
	if req.Hours <= 0 {
		return TimeEntry{}, errors.New("工时必须大于 0")
	}
	if req.ActivityID <= 0 {
		return TimeEntry{}, errors.New("请选择工时活动")
	}
	entry := map[string]any{
		"hours":       req.Hours,
		"activity_id": req.ActivityID,
	}
	if req.IssueID > 0 {
		entry["issue_id"] = req.IssueID
	} else {
		entry["project_id"] = req.ProjectID
	}
	if strings.TrimSpace(req.SpentOn) != "" {
		entry["spent_on"] = strings.TrimSpace(req.SpentOn)
	}
	if strings.TrimSpace(req.Comments) != "" {
		entry["comments"] = strings.TrimSpace(req.Comments)
	}
	var d struct {
		TimeEntry timeEntryJSON `json:"time_entry"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "time_entries.json", map[string]any{"time_entry": entry}, &d); err != nil {
		return TimeEntry{}, err
	}
	issueID := 0
	if d.TimeEntry.Issue != nil {
		issueID = d.TimeEntry.Issue.ID
	}
	return TimeEntry{
		ID:        d.TimeEntry.ID,
		Project:   d.TimeEntry.Project,
		IssueID:   issueID,
		Activity:  d.TimeEntry.Activity,
		Hours:     d.TimeEntry.Hours,
		Comments:  d.TimeEntry.Comments,
		SpentOn:   d.TimeEntry.SpentOn,
		CreatedOn: d.TimeEntry.CreatedOn,
	}, nil
}

// UpdateTimeEntry 更新一条已登记的工时记录（PUT time_entries/{id}.json）。
func (c *Client) UpdateTimeEntry(ctx context.Context, req UpdateTimeEntryRequest) error {
	if req.ID <= 0 {
		return errors.New("无效的工时记录编号")
	}
	if req.Hours <= 0 {
		return errors.New("工时必须大于 0")
	}
	if req.ActivityID <= 0 {
		return errors.New("请选择工时活动")
	}
	entry := map[string]any{
		"hours":       req.Hours,
		"activity_id": req.ActivityID,
		"comments":    strings.TrimSpace(req.Comments),
	}
	if req.IssueID > 0 {
		entry["issue_id"] = req.IssueID
		if req.ProjectID > 0 {
			entry["project_id"] = req.ProjectID
		}
	} else if req.ProjectID > 0 {
		entry["project_id"] = req.ProjectID
	}
	if spent := strings.TrimSpace(req.SpentOn); spent != "" {
		entry["spent_on"] = spent
	}
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("time_entries/%d.json", req.ID), map[string]any{"time_entry": entry}, nil)
}

// DeleteTimeEntry 删除一条已登记的工时记录（DELETE time_entries/{id}.json）。
func (c *Client) DeleteTimeEntry(ctx context.Context, id int) error {
	if id <= 0 {
		return errors.New("无效的工时记录编号")
	}
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("time_entries/%d.json", id), nil, nil)
}

func (c *Client) readChecklistDone(ctx context.Context, issueID, itemID int) (done bool, ok bool) {
	if issueID <= 0 || itemID <= 0 {
		return false, false
	}
	var cd struct {
		Checklists []ChecklistItem `json:"checklists"`
	}
	if err := c.get(ctx, fmt.Sprintf("issues/%d/checklists.json", issueID), nil, &cd); err == nil {
		for _, it := range cd.Checklists {
			if it.ID == itemID {
				return it.Done, true
			}
		}
	}
	var d struct {
		Issue Issue `json:"issue"`
	}
	if err := c.get(ctx, fmt.Sprintf("issues/%d.json", issueID), url.Values{"include": {"checklists"}}, &d); err == nil {
		for _, it := range d.Issue.Checklists {
			if it.ID == itemID {
				return it.Done, true
			}
		}
	}
	return false, false
}

func (c *Client) doChecklistForm(ctx context.Context, method, path string, done bool) error {
	val := "false"
	if done {
		val = "true"
	}
	form := url.Values{"is_done": {val}}.Encode()
	u := c.base.JoinPath(path)
	u.RawQuery = form
	req, err := http.NewRequestWithContext(ctx, method, u.String(), strings.NewReader(form))
	if err != nil {
		return errors.New("无效请求")
	}
	req.Header.Set("X-Redmine-API-Key", c.key)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.http.Do(req)
	if err != nil {
		return c.mapTransportErr(ctx, err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	return Status(res.StatusCode)
}

// ToggleChecklistItem 切换检查列表项勾选状态。
// 按多种 Redmine Checklists 插件兼容端点依次尝试，并在每次 2xx 后回读校验实际状态是否已落库。
func (c *Client) ToggleChecklistItem(ctx context.Context, issueID, itemID int, subject string, done bool) error {
	if itemID <= 0 {
		return errors.New("无效检查项编号")
	}
	subject = strings.TrimSpace(subject)
	checklistPayload := map[string]any{"is_done": done}
	issueItemPayload := map[string]any{"id": itemID, "is_done": done}
	if subject != "" {
		checklistPayload["subject"] = subject
		issueItemPayload["subject"] = subject
	}
	attempts := []func() error{
		func() error {
			return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("checklists/%d.json", itemID), map[string]any{
				"checklist": checklistPayload,
			}, nil)
		},
		func() error {
			return c.doChecklistForm(ctx, http.MethodPut, fmt.Sprintf("checklists/done/%d", itemID), done)
		},
		func() error {
			return c.doChecklistForm(ctx, http.MethodPut, fmt.Sprintf("checklists/%d/done", itemID), done)
		},
		func() error {
			if issueID <= 0 {
				return Status(http.StatusNotFound)
			}
			return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("issues/%d.json", issueID), map[string]any{
				"issue": map[string]any{
					"checklists_attributes": []map[string]any{issueItemPayload},
				},
			}, nil)
		},
	}
	var lastErr error
	anyOK := false
	sawMismatch := false
	for _, attempt := range attempts {
		err := attempt()
		if err != nil {
			if errors.Is(err, Status(http.StatusUnauthorized)) {
				return err
			}
			lastErr = err
			continue
		}
		anyOK = true
		actual, ok := c.readChecklistDone(ctx, issueID, itemID)
		if !ok || actual == done {
			return nil
		}
		sawMismatch = true
	}
	if sawMismatch || anyOK {
		return errors.New("检查项未能写入服务器，请检查插件权限或服务端接口")
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("检查项更新失败")
}

var validRelationTypes = map[string]bool{
	"relates":     true,
	"duplicates":  true,
	"duplicated":  true,
	"blocks":      true,
	"blocked":     true,
	"precedes":    true,
	"follows":     true,
	"copied_to":   true,
	"copied_from": true,
}

// CreateRelation 在两个工单之间创建关联关系。
func (c *Client) CreateRelation(ctx context.Context, issueID, targetID int, relationType string) (Relation, error) {
	if issueID <= 0 || targetID <= 0 {
		return Relation{}, errors.New("请输入有效的目标工单编号")
	}
	if issueID == targetID {
		return Relation{}, errors.New("不能关联当前工单自身")
	}
	rt := strings.TrimSpace(relationType)
	if rt == "" {
		rt = "relates"
	}
	if !validRelationTypes[rt] {
		return Relation{}, errors.New("不支持的关联类型")
	}
	payload := map[string]any{
		"relation": map[string]any{
			"issue_to_id":   targetID,
			"relation_type": rt,
		},
	}
	var d struct {
		Relation Relation `json:"relation"`
	}
	if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("issues/%d/relations.json", issueID), payload, &d); err != nil {
		return Relation{}, err
	}
	return d.Relation, nil
}

// JournalRevision identifies the issue and the exact note shown to its author.
type JournalRevision struct {
	IssueID, JournalID, AuthorID int
	IssueUpdated, Updated, Notes string
	Private                      bool
}

func (x *Issue) JournalRevision(i int) JournalRevision {
	j := x.Journals[i]
	return JournalRevision{x.ID, j.ID, j.User.ID, x.Updated, j.Updated, j.Notes, j.Private}
}

// UpdateJournal clears only the notes on deletion. Redmine retains field changes.
func (c *Client) UpdateJournal(ctx context.Context, original JournalRevision, notes string) error {
	if original.IssueID <= 0 || original.JournalID <= 0 || original.AuthorID <= 0 || original.IssueUpdated == "" || original.Notes == "" {
		return errors.New("缺少评论版本信息，请刷新后重试")
	}
	var current struct{ Issue Issue }
	if err := c.get(ctx, fmt.Sprintf("issues/%d.json", original.IssueID), url.Values{"include": {"journals"}}, &current); err != nil {
		return err
	}
	for i, j := range current.Issue.Journals {
		if j.ID != original.JournalID {
			continue
		}
		if current.Issue.JournalRevision(i) != original {
			break
		}
		return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("journals/%d.json", j.ID), map[string]any{"journal": map[string]string{"notes": notes}}, nil)
	}
	return errors.New("工单或评论已变更，请刷新并核对后重试")
}
