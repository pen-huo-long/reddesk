// Package redmine provides API access to a single Redmine instance.
package redmine

import (
	"cmp"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Client struct {
	base          *url.URL
	key           string
	http          *http.Client
	wikiParentsMu sync.Mutex
	wikiParents   map[string]map[string]string
}

type Status int

func (s Status) Error() string {
	switch s {
	case 401:
		return "认证失效，请重新连接"
	case 403:
		return "无权访问此资源"
	case 404:
		return "未找到资源，请检查实例路径或编号"
	case 409:
		return "存在并发冲突，请刷新后重试"
	case 422:
		return "输入内容未通过服务器校验"
	case 429:
		return "请求过于频繁，请稍后重试"
	}
	return fmt.Sprintf("服务器响应 HTTP %d", s)
}

func New(raw, key string) (*Client, error) {
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return nil, errors.New("请输入 HTTPS 实例地址，可包含部署子路径")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	key = strings.TrimSpace(key)
	if key == "" || strings.ContainsAny(key, "\r\n") {
		return nil, errors.New("请填写有效 API Key")
	}
	var transport http.RoundTripper
	if base, ok := http.DefaultTransport.(*http.Transport); ok && base != nil {
		cloned := base.Clone()
		cloned.MaxIdleConns = 16
		cloned.MaxIdleConnsPerHost = 8
		cloned.IdleConnTimeout = 60 * time.Second
		transport = cloned
	}
	return &Client{base: u, key: key, http: &http.Client{
		Timeout:       20 * time.Second,
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (c *Client) Base() string { return c.base.String() }

func (c *Client) get(ctx context.Context, path string, q url.Values, to any) error {
	u := c.base.JoinPath(path)
	u.RawQuery = q.Encode()
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if e != nil {
		return errors.New("无效请求")
	}
	req.Header.Set("X-Redmine-API-Key", c.key)
	req.Header.Set("Accept", "application/json")
	res, e := c.http.Do(req)
	if e != nil {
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
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return Status(res.StatusCode)
	}
	const limit = 24 << 20
	b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil || len(b) > limit {
		return errors.New("读取失败或响应超过 24 MiB")
	}
	if json.Unmarshal(b, to) != nil {
		return errors.New("响应不是预期的 JSON，请检查实例地址及 API 权限")
	}
	return nil
}

type Ref struct {
	ID         int
	Name       string
	Identifier string `json:"identifier,omitempty"`
	Subject    string
	Value      any
	Multiple   bool `json:"multiple,omitempty"`
	IsClosed   bool `json:"is_closed,omitempty"`
	Parent     *Ref `json:"parent,omitempty"`
}

type IssueBrief struct {
	ID       int
	Tracker  string
	Subject  string
	Status   string
	Priority string
	Assignee string
	Project  Ref
	Progress int
	Closed   bool
	Updated  string
}

// IsDimmedIssueStatus 判断工单状态是否应置灰并加删除线（如已关闭、已验证、已拒绝等）。
func IsDimmedIssueStatus(status string, isClosed bool, closedOn string) bool {
	if isClosed || strings.TrimSpace(closedOn) != "" {
		return true
	}
	s := strings.ToLower(strings.TrimSpace(status))
	if s == "" {
		return false
	}
	for _, kw := range []string{"closed", "verified", "rejected", "已关闭", "已验证", "已拒绝"} {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

type ChildIssue struct {
	ID       int
	Tracker  Ref
	Subject  string
	Status   string `json:"-"`
	Assignee string `json:"-"`
	Progress int    `json:"-"`
}

type CustomFieldOption struct {
	Value string
	Label string
}

type CustomFieldDef struct {
	ID             int
	Name           string
	Format         string
	PossibleValues []string
	Options        []CustomFieldOption
	Required       bool
	Multiple       bool
	DefaultValue   string
}

type IssuePageMeta struct {
	TrackerID        int
	StatusID         int
	CoreFields       map[string]bool
	RequiredCore     map[string]bool
	CustomFieldOrder []int
	CustomFields     map[int]CustomFieldDef
	AllowedStatuses  []Ref
	Users            map[int]string
	MentionUserIDs   []int
}

type Relation struct {
	From     int    `json:"issue_id"`
	To       int    `json:"issue_to_id"`
	Kind     string `json:"relation_type"`
	Subject  string `json:"-"`
	Status   string `json:"-"`
	Tracker  string `json:"-"`
	Assignee string `json:"-"`
	Progress int    `json:"-"`
}

type ChecklistItem struct {
	ID       int    `json:"id"`
	Subject  string `json:"subject"`
	Done     bool   `json:"is_done"`
	Position int    `json:"position"`
	Section  bool   `json:"is_section"`
}

type Issue struct {
	ID                                                           int
	Project, Tracker, Status, Priority, Author, Category, Parent Ref
	ParentStatus                                                 string `json:"-"`
	ParentTracker                                                string `json:"-"`
	Subject, Description                                         string
	Assignee                                                     Ref      `json:"assigned_to"`
	Version                                                      Ref      `json:"fixed_version"`
	Start                                                        string   `json:"start_date"`
	Due                                                          string   `json:"due_date"`
	Created                                                      string   `json:"created_on"`
	Updated                                                      string   `json:"updated_on"`
	Closed                                                       string   `json:"closed_on"`
	Private                                                      bool     `json:"is_private"`
	Progress                                                     int      `json:"done_ratio"`
	Estimate                                                     *float64 `json:"estimated_hours"`
	Spent                                                        *float64 `json:"spent_hours"`
	TotalSpent                                                   *float64 `json:"total_spent_hours"`
	TotalEstimate                                                *float64 `json:"total_estimated_hours"`
	Fields                                                       []Ref    `json:"custom_fields"`
	Watchers                                                     []Ref
	Children                                                     []ChildIssue
	Allowed                                                      []Ref `json:"allowed_statuses"`
	Relations                                                    []Relation
	Journals                                                     []struct {
		ID      int
		User    Ref
		Created string `json:"created_on"`
		Updated string `json:"updated_on"`
		Notes   string
		Private bool `json:"private_notes"`
		Details []struct {
			Property, Name string
			Old            any `json:"old_value"`
			New            any `json:"new_value"`
		}
	}
	Attachments []Attachment
	Changesets  []struct{ Revision, Comments string }
	Checklists  []ChecklistItem `json:"checklists,omitempty"`
}

type User struct {
	ID                         int
	Login, Firstname, Lastname string
	AvatarURL                  string `json:"avatar_url,omitempty"`
}

// DisplayName 返回用户展示姓名，姓名均为空时回退登录名。
func (u User) DisplayName() string {
	name := strings.TrimSpace(u.Lastname + u.Firstname)
	if name != "" {
		return name
	}
	return strings.TrimSpace(u.Login)
}

// UsersByIDs 按 ID 批量读取用户姓名与登录名（上限 20 个，无权限或 404 静默跳过）。
func (c *Client) UsersByIDs(ctx context.Context, ids []int) map[int]User {
	if c == nil || len(ids) == 0 {
		return nil
	}
	seen := make(map[int]bool, len(ids))
	out := make(map[int]User)
	const maxUsers = 20
	count := 0
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if count >= maxUsers {
			break
		}
		count++
		var d struct {
			User User `json:"user"`
		}
		if err := c.get(ctx, fmt.Sprintf("users/%d.json", id), nil, &d); err != nil {
			continue
		}
		if d.User.ID > 0 {
			out[d.User.ID] = d.User
		}
	}
	return out
}

// UserAvatar 按同源 HTTPS 拉取当前用户头像（优先 avatar_url，其次常见 Redmine 头像插件端点）。
// 未配置头像或返回非图片时返回 (nil, nil)，不影响登录与正常使用。
func (c *Client) UserAvatar(ctx context.Context, userID int, avatarURL string) ([]byte, error) {
	if c == nil || c.base == nil || userID <= 0 {
		return nil, nil
	}
	var candidates []string
	addCand := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		u, err := url.Parse(raw)
		if err != nil {
			return
		}
		if u.IsAbs() {
			if !strings.EqualFold(u.Scheme, "https") || !strings.EqualFold(u.Host, c.base.Host) {
				return
			}
		} else {
			u = c.base.ResolveReference(u)
		}
		if !strings.EqualFold(u.Scheme, "https") || !strings.EqualFold(u.Host, c.base.Host) {
			return
		}
		s := u.String()
		for _, prev := range candidates {
			if prev == s {
				return
			}
		}
		candidates = append(candidates, s)
	}
	addCand(avatarURL)
	addCand(c.base.JoinPath("account", "get_avatar", strconv.Itoa(userID)).String())
	addCand(c.base.JoinPath("users", strconv.Itoa(userID), "avatar").String())

	const maxAvatarBytes = 2 << 20
	for _, target := range candidates {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			continue
		}
		req.Header.Set("X-Redmine-API-Key", c.key)
		req.Header.Set("Accept", "image/*")
		res, err := c.http.Do(req)
		if err != nil {
			continue
		}
		ct := strings.ToLower(res.Header.Get("Content-Type"))
		if res.StatusCode != http.StatusOK || !strings.HasPrefix(ct, "image/") {
			_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
			res.Body.Close()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, maxAvatarBytes+1))
		res.Body.Close()
		if err != nil || len(data) == 0 || len(data) > maxAvatarBytes {
			continue
		}
		return data, nil
	}
	return nil, nil
}

func (c *Client) Me(ctx context.Context) (User, error) {
	var d struct{ User User }
	err := c.get(ctx, "users/current.json", nil, &d)
	if err == nil && d.User.ID <= 0 {
		err = errors.New("未识别当前账号")
	}
	return d.User, err
}

func (c *Client) Issue(ctx context.Context, id int) (Issue, error) {
	var d struct{ Issue Issue }
	e := c.get(ctx, fmt.Sprintf("issues/%d.json", id), url.Values{"include": {"journals,attachments,relations,children,watchers,allowed_statuses,changesets,checklists"}}, &d)
	if e == nil && d.Issue.ID != id {
		e = errors.New("详情编号不匹配")
	}
	if e == nil {
		if len(d.Issue.Checklists) == 0 {
			var cd struct {
				Checklists []ChecklistItem `json:"checklists"`
			}
			if cerr := c.get(ctx, fmt.Sprintf("issues/%d/checklists.json", id), nil, &cd); cerr == nil && len(cd.Checklists) > 0 {
				d.Issue.Checklists = cd.Checklists
			}
		}
		if len(d.Issue.Checklists) > 1 {
			slices.SortStableFunc(d.Issue.Checklists, func(a, b ChecklistItem) int {
				return cmp.Compare(a.Position, b.Position)
			})
		}
		c.fillRelated(ctx, &d.Issue)
	}
	return d.Issue, e
}

func (c *Client) fillRelated(ctx context.Context, issue *Issue) {
	seen := make(map[int]bool)
	var ids []int
	add := func(id int) {
		if id > 0 && id != issue.ID && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if issue.Parent.ID > 0 && issue.Parent.Subject == "" {
		add(issue.Parent.ID)
	}
	for _, ch := range issue.Children {
		add(ch.ID)
	}
	for _, rel := range issue.Relations {
		other := rel.To
		if other == issue.ID {
			other = rel.From
		}
		add(other)
	}
	if len(ids) == 0 {
		return
	}

	byID := make(map[int]Issue, len(ids))
	for start := 0; start < len(ids); start += 50 {
		end := min(start+50, len(ids))
		parts := make([]string, 0, end-start)
		for _, id := range ids[start:end] {
			parts = append(parts, strconv.Itoa(id))
		}
		var d struct {
			Issues []Issue
		}
		if e := c.get(ctx, "issues.json", url.Values{
			"issue_id":  {strings.Join(parts, ",")},
			"status_id": {"*"},
			"limit":     {"100"},
		}, &d); e != nil {
			continue
		}
		for _, item := range d.Issues {
			if item.ID > 0 {
				byID[item.ID] = item
			}
		}
	}

	if item, ok := byID[issue.Parent.ID]; ok {
		if issue.Parent.Subject == "" {
			issue.Parent.Subject = item.Subject
		}
		issue.ParentStatus = item.Status.Name
		issue.ParentTracker = item.Tracker.Name
	}
	for i := range issue.Children {
		if item, ok := byID[issue.Children[i].ID]; ok {
			if issue.Children[i].Subject == "" {
				issue.Children[i].Subject = item.Subject
			}
			if issue.Children[i].Tracker.Name == "" {
				issue.Children[i].Tracker = item.Tracker
			}
			issue.Children[i].Status = item.Status.Name
			issue.Children[i].Assignee = item.Assignee.Name
			issue.Children[i].Progress = item.Progress
		}
	}
	for i := range issue.Relations {
		other := issue.Relations[i].To
		if other == issue.ID {
			other = issue.Relations[i].From
		}
		if item, ok := byID[other]; ok {
			issue.Relations[i].Subject = item.Subject
			issue.Relations[i].Status = item.Status.Name
			issue.Relations[i].Tracker = item.Tracker.Name
			issue.Relations[i].Assignee = item.Assignee.Name
			issue.Relations[i].Progress = item.Progress
		}
	}
}

func (c *Client) IssueBriefs(ctx context.Context, ids []int) (map[int]IssueBrief, error) {
	seen := make(map[int]bool, len(ids))
	uniq := make([]int, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	if len(uniq) == 0 {
		return nil, nil
	}
	out := make(map[int]IssueBrief, len(uniq))
	for start := 0; start < len(uniq); start += 50 {
		end := min(start+50, len(uniq))
		parts := make([]string, 0, end-start)
		for _, id := range uniq[start:end] {
			parts = append(parts, strconv.Itoa(id))
		}
		var d struct {
			Issues []Issue
		}
		if err := c.get(ctx, "issues.json", url.Values{
			"issue_id":  {strings.Join(parts, ",")},
			"status_id": {"*"},
			"limit":     {"100"},
		}, &d); err != nil {
			return out, err
		}
		for _, item := range d.Issues {
			if item.ID <= 0 {
				continue
			}
			out[item.ID] = IssueBrief{
				ID:       item.ID,
				Tracker:  item.Tracker.Name,
				Subject:  item.Subject,
				Status:   item.Status.Name,
				Priority: item.Priority.Name,
				Assignee: item.Assignee.Name,
				Project:  item.Project,
				Progress: item.Progress,
				Closed:   IsDimmedIssueStatus(item.Status.Name, item.Status.IsClosed, item.Closed),
				Updated:  item.Updated,
			}
		}
	}
	return out, nil
}

type WikiParent struct {
	Title string `json:"title"`
}

type Wiki struct {
	Attachments []Attachment
	Title, Text string
	Version     int
	Author      Ref
	Updated     string      `json:"updated_on"`
	Parent      *WikiParent `json:"parent,omitempty"`
	Ancestors   []string    `json:"-"`
}

func (c *Client) wikiIndexParents(ctx context.Context, project string, refresh bool) map[string]string {
	c.wikiParentsMu.Lock()
	if !refresh && c.wikiParents != nil {
		if idx, ok := c.wikiParents[project]; ok {
			c.wikiParentsMu.Unlock()
			return idx
		}
	}
	c.wikiParentsMu.Unlock()

	var idxResp struct {
		Pages []struct {
			Title  string      `json:"title"`
			Parent *WikiParent `json:"parent,omitempty"`
		} `json:"wiki_pages"`
	}
	if err := c.get(ctx, "projects/"+url.PathEscape(project)+"/wiki/index.json", nil, &idxResp); err != nil {
		return nil
	}
	parents := make(map[string]string, len(idxResp.Pages))
	for _, p := range idxResp.Pages {
		t := strings.TrimSpace(p.Title)
		if t == "" || p.Parent == nil {
			continue
		}
		if pt := strings.TrimSpace(p.Parent.Title); pt != "" {
			parents[t] = pt
		}
	}
	c.wikiParentsMu.Lock()
	if c.wikiParents == nil {
		c.wikiParents = make(map[string]map[string]string)
	}
	c.wikiParents[project] = parents
	c.wikiParentsMu.Unlock()
	return parents
}

func buildWikiAncestors(currentTitle, parentTitle string, parents map[string]string) []string {
	parentTitle = strings.TrimSpace(parentTitle)
	if parentTitle == "" {
		return nil
	}
	seen := map[string]bool{}
	if ct := strings.TrimSpace(currentTitle); ct != "" {
		seen[ct] = true
	}
	var rev []string
	cur := parentTitle
	for cur != "" && len(rev) < 16 && !seen[cur] {
		seen[cur] = true
		rev = append(rev, cur)
		cur = strings.TrimSpace(parents[cur])
	}
	slices.Reverse(rev)
	return rev
}

func (c *Client) Wiki(ctx context.Context, r Row) (Wiki, error) {
	var d struct {
		Page Wiki `json:"wiki_page"`
	}
	if r.Wiki == "" || r.Project == "" || strings.ContainsAny(r.Project, "/\\") || r.Project == ".." {
		return Wiki{}, errors.New("无效 Wiki 路径")
	}
	e := c.get(ctx, "projects/"+url.PathEscape(r.Project)+"/wiki/"+url.PathEscape(r.Wiki)+".json", url.Values{"include": {"attachments"}}, &d)
	if e == nil && d.Page.Title == "" {
		e = errors.New("无法读取 Wiki 正文")
	}
	if e == nil && d.Page.Parent != nil && strings.TrimSpace(d.Page.Parent.Title) != "" {
		parents := c.wikiIndexParents(ctx, r.Project, false)
		if _, ok := parents[d.Page.Title]; !ok && parents != nil {
			// Refresh once when the page parent was newly created/renamed since caching.
			if refreshed := c.wikiIndexParents(ctx, r.Project, true); refreshed != nil {
				parents = refreshed
			}
		}
		d.Page.Ancestors = buildWikiAncestors(d.Page.Title, d.Page.Parent.Title, parents)
	}
	return d.Page, e
}

type Catalog struct {
	Projects, Trackers, Priorities, Statuses, Activities []Ref
	CustomFields                                         map[int]CustomFieldDef
	Partial                                              bool
}

func (c *Client) Catalog(ctx context.Context) Catalog {
	var a Catalog
	for _, v := range []struct {
		path, key string
		dest      *[]Ref
	}{
		{"trackers", "trackers", &a.Trackers},
		{"issue_statuses", "issue_statuses", &a.Statuses},
		{"enumerations/issue_priorities", "issue_priorities", &a.Priorities},
		{"enumerations/time_entry_activities", "time_entry_activities", &a.Activities},
		{"projects", "projects", &a.Projects},
	} {
		for offset := 0; offset < 5000; {
			var d map[string]json.RawMessage
			e := c.get(ctx, v.path+".json", url.Values{"limit": {"100"}, "offset": {strconv.Itoa(offset)}}, &d)
			var refs []Ref
			var total int
			if e != nil || json.Unmarshal(d[v.key], &refs) != nil {
				a.Partial = true
				break
			}
			*v.dest = append(*v.dest, refs...)
			offset += len(refs)
			if json.Unmarshal(d["total_count"], &total) != nil || offset >= total || len(refs) == 0 {
				break
			}
		}
	}
	// 非管理员账号调用 custom_fields.json 常返回 403，静默忽略且不影响 Partial 标记。
	var cfResp struct {
		CustomFields []struct {
			ID             int    `json:"id"`
			Name           string `json:"name"`
			FieldFormat    string `json:"field_format"`
			IsRequired     bool   `json:"is_required"`
			Multiple       bool   `json:"multiple"`
			DefaultValue   string `json:"default_value"`
			PossibleValues []struct {
				Value string `json:"value"`
			} `json:"possible_values"`
		} `json:"custom_fields"`
	}
	if c.get(ctx, "custom_fields.json", nil, &cfResp) == nil && len(cfResp.CustomFields) > 0 {
		a.CustomFields = make(map[int]CustomFieldDef, len(cfResp.CustomFields))
		for _, f := range cfResp.CustomFields {
			if f.ID <= 0 {
				continue
			}
			var vals []string
			for _, pv := range f.PossibleValues {
				if pv.Value != "" {
					vals = append(vals, pv.Value)
				}
			}
			a.CustomFields[f.ID] = CustomFieldDef{
				ID:             f.ID,
				Name:           f.Name,
				Format:         f.FieldFormat,
				PossibleValues: vals,
				Required:       f.IsRequired,
				Multiple:       f.Multiple,
				DefaultValue:   f.DefaultValue,
			}
		}
	}
	return a
}

type ProjectCatalog struct {
	Trackers     []Ref
	Versions     []Ref
	AllVersions  []Ref
	Categories   []Ref
	Members      []Ref
	CustomFields []Ref
}

type versionJSON struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	DueDate string `json:"due_date"`
}

func sortVersionJSON(list []versionJSON) {
	slices.SortStableFunc(list, func(a, b versionJSON) int {
		aDue := strings.TrimSpace(a.DueDate)
		bDue := strings.TrimSpace(b.DueDate)
		if aDue != "" && bDue == "" {
			return -1
		}
		if aDue == "" && bDue != "" {
			return 1
		}
		if aDue != bDue {
			return cmp.Compare(aDue, bDue)
		}
		an := strings.ToLower(strings.TrimSpace(a.Name))
		bn := strings.ToLower(strings.TrimSpace(b.Name))
		if an != bn {
			return cmp.Compare(an, bn)
		}
		return cmp.Compare(a.ID, b.ID)
	})
}

var (
	htmlIssueFormRe  = regexp.MustCompile(`(?is)<form\b[^>]*\bid="issue-form"[^>]*>(.*?)</form>`)
	htmlPBlockRe     = regexp.MustCompile(`(?is)<p\b[^>]*>(.*?)</p>`)
	htmlLabelTagRe   = regexp.MustCompile(`(?is)<label\b([^>]*)>(.*?)</label>`)
	htmlForAttrRe    = regexp.MustCompile(`(?i)\bfor="([^"]+)"`)
	htmlCFNameAttrRe = regexp.MustCompile(`(?i)name="issue\[custom_field_values\]\[(\d+)\](?:\[\])?"`)
	htmlSelectByIDRe = regexp.MustCompile(`(?is)<select\b[^>]*\bid="(issue_(?:tracker|status)_id)"[^>]*>(.*?)</select>`)
	htmlOptionFullRe = regexp.MustCompile(`(?is)<option\b([^>]*)>(.*?)</option>`)
	htmlCFSelectRe   = regexp.MustCompile(`(?is)<select\b([^>]*\bid="issue_custom_field_values_(\d+)"[^>]*)>(.*?)</select>`)
	htmlCFInputRe    = regexp.MustCompile(`(?is)<input\b([^>]*\bid="issue_custom_field_values_(\d+)"[^>]*)>`)
	htmlCFTextareaRe = regexp.MustCompile(`(?is)<textarea\b([^>]*\bid="issue_custom_field_values_(\d+)"[^>]*)>`)
	htmlCFCheckboxRe = regexp.MustCompile(`(?is)<input\b[^>]*name="issue\[custom_field_values\]\[(\d+)\]\[\]"[^>]*>`)
	htmlOptionRe     = regexp.MustCompile(`(?is)<option\b[^>]*value="([^"]*)"[^>]*>(.*?)</option>`)
	htmlUserLinkRe   = regexp.MustCompile(`(?is)<a\b[^>]*href="[^"]*?/users/(\d+)(?:[/?#][^"]*)?"[^>]*>(.*?)</a>`)
	htmlTagRe        = regexp.MustCompile(`(?s)<[^>]*>`)
	htmlClassRe      = regexp.MustCompile(`(?i)\bclass="([^"]*)"`)
	htmlTypeRe       = regexp.MustCompile(`(?i)\btype="([^"]*)"`)
	htmlValueAttrRe  = regexp.MustCompile(`(?i)\bvalue="([^"]*)"`)
	htmlDigitsRe     = regexp.MustCompile(`^[0-9]+$`)
)

func stripHTMLText(s string) string {
	s = htmlTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.TrimSpace(s)
}

func inferCFFormatFromAttrs(attrs string) string {
	cls := ""
	if m := htmlClassRe.FindStringSubmatch(attrs); m != nil {
		cls = " " + strings.ToLower(m[1]) + " "
	}
	typ := ""
	if m := htmlTypeRe.FindStringSubmatch(attrs); m != nil {
		typ = strings.ToLower(m[1])
	}
	switch {
	case strings.Contains(cls, " bool_cf "):
		return "bool"
	case strings.Contains(cls, " date_cf ") || typ == "date":
		return "date"
	case strings.Contains(cls, " user_cf "):
		return "user"
	case strings.Contains(cls, " version_cf "):
		return "version"
	case strings.Contains(cls, " list_cf "):
		return "list"
	case strings.Contains(cls, " int_cf "):
		return "int"
	case strings.Contains(cls, " float_cf "):
		return "float"
	case strings.Contains(cls, " string_cf "):
		return "string"
	default:
		return ""
	}
}

func parseIssueFormMeta(text string) IssuePageMeta {
	var out IssuePageMeta
	formHTML := text
	if fm := htmlIssueFormRe.FindStringSubmatch(text); fm != nil {
		formHTML = fm[1]
	}

	// 解析当前跟踪类型、状态与允许的状态列表
	for _, sm := range htmlSelectByIDRe.FindAllStringSubmatch(formHTML, -1) {
		selID, body := sm[1], sm[2]
		for _, om := range htmlOptionFullRe.FindAllStringSubmatch(body, -1) {
			attrs, inner := om[1], om[2]
			vm := htmlValueAttrRe.FindStringSubmatch(attrs)
			if vm == nil {
				continue
			}
			id, err := strconv.Atoi(strings.TrimSpace(html.UnescapeString(vm[1])))
			if err != nil || id <= 0 {
				continue
			}
			name := stripHTMLText(inner)
			selected := strings.Contains(strings.ToLower(attrs), "selected")
			if selID == "issue_tracker_id" && selected {
				out.TrackerID = id
			} else if selID == "issue_status_id" {
				out.AllowedStatuses = append(out.AllowedStatuses, Ref{ID: id, Name: name})
				if selected {
					out.StatusID = id
				}
			}
		}
	}

	out.CoreFields = make(map[string]bool)
	out.RequiredCore = make(map[string]bool)
	out.CustomFields = make(map[int]CustomFieldDef)
	seenCF := make(map[int]bool)
	addCFOrder := func(id int) {
		if id > 0 && !seenCF[id] {
			seenCF[id] = true
			out.CustomFieldOrder = append(out.CustomFieldOrder, id)
		}
	}

	// 逐个 <p> 解析核心/自定义字段标签、顺序与必填标星
	for _, pm := range htmlPBlockRe.FindAllStringSubmatch(formHTML, -1) {
		pHTML := pm[1]
		lm := htmlLabelTagRe.FindStringSubmatch(pHTML)
		if lm == nil {
			continue
		}
		labelAttrs, labelInner := lm[1], lm[2]
		rawText := html.UnescapeString(htmlTagRe.ReplaceAllString(labelInner, ""))
		required := strings.Contains(strings.ToLower(labelInner), `class="required"`) || strings.Contains(rawText, "*")
		cleanName := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(rawText, "*", ""), "\u00a0", " "))

		forID := ""
		if fm := htmlForAttrRe.FindStringSubmatch(labelAttrs); fm != nil {
			forID = strings.TrimSpace(fm[1])
		}
		if strings.HasPrefix(forID, "issue_custom_field_values_") {
			idStr := strings.TrimPrefix(forID, "issue_custom_field_values_")
			if id, err := strconv.Atoi(idStr); err == nil && id > 0 {
				addCFOrder(id)
				def := out.CustomFields[id]
				def.ID = id
				if cleanName != "" {
					def.Name = cleanName
				}
				if required {
					def.Required = true
				}
				out.CustomFields[id] = def
				continue
			}
		}
		if cfm := htmlCFNameAttrRe.FindStringSubmatch(pHTML); cfm != nil {
			if id, err := strconv.Atoi(cfm[1]); err == nil && id > 0 {
				addCFOrder(id)
				def := out.CustomFields[id]
				def.ID = id
				if cleanName != "" {
					def.Name = cleanName
				}
				if required {
					def.Required = true
				}
				out.CustomFields[id] = def
				continue
			}
		}
		if strings.HasPrefix(forID, "issue_") {
			core := strings.TrimPrefix(forID, "issue_")
			out.CoreFields[core] = true
			if required {
				out.RequiredCore[core] = true
			}
		}
	}

	for _, m := range htmlCFSelectRe.FindAllStringSubmatch(formHTML, -1) {
		attrs, idStr, body := m[1], m[2], m[3]
		id, err := strconv.Atoi(idStr)
		if err != nil || id <= 0 {
			continue
		}
		addCFOrder(id)
		format := inferCFFormatFromAttrs(attrs)
		if format == "" {
			format = "list"
		}
		required := strings.Contains(strings.ToLower(attrs), "required")
		var opts []CustomFieldOption
		var vals []string
		for _, om := range htmlOptionRe.FindAllStringSubmatch(body, -1) {
			val := html.UnescapeString(om[1])
			lbl := stripHTMLText(om[2])
			opts = append(opts, CustomFieldOption{Value: val, Label: lbl})
			if val != "" {
				vals = append(vals, val)
			}
		}
		def := out.CustomFields[id]
		def.ID = id
		if def.Format == "" {
			def.Format = format
		}
		if len(opts) > 0 {
			def.PossibleValues = vals
			def.Options = opts
		}
		if required {
			def.Required = true
		}
		if strings.Contains(strings.ToLower(attrs), "multiple") {
			def.Multiple = true
		}
		out.CustomFields[id] = def
	}
	for _, m := range htmlCFInputRe.FindAllStringSubmatch(formHTML, -1) {
		attrs, idStr := m[1], m[2]
		id, err := strconv.Atoi(idStr)
		if err != nil || id <= 0 {
			continue
		}
		addCFOrder(id)
		def := out.CustomFields[id]
		def.ID = id
		if def.Format == "" {
			def.Format = inferCFFormatFromAttrs(attrs)
		}
		if strings.Contains(strings.ToLower(attrs), "required") {
			def.Required = true
		}
		out.CustomFields[id] = def
	}
	for _, m := range htmlCFTextareaRe.FindAllStringSubmatch(formHTML, -1) {
		attrs, idStr := m[1], m[2]
		id, err := strconv.Atoi(idStr)
		if err != nil || id <= 0 {
			continue
		}
		addCFOrder(id)
		def := out.CustomFields[id]
		def.ID = id
		if def.Format == "" {
			if f := inferCFFormatFromAttrs(attrs); f != "" {
				def.Format = f
			} else {
				def.Format = "text"
			}
		}
		if strings.Contains(strings.ToLower(attrs), "required") {
			def.Required = true
		}
		out.CustomFields[id] = def
	}
	checkboxCounts := make(map[int]int)
	checkboxAllDigits := make(map[int]bool)
	for _, m := range htmlCFCheckboxRe.FindAllStringSubmatch(formHTML, -1) {
		id, err := strconv.Atoi(m[1])
		if err != nil || id <= 0 {
			continue
		}
		addCFOrder(id)
		tag := m[0]
		vm := htmlValueAttrRe.FindStringSubmatch(tag)
		val := ""
		if vm != nil {
			val = strings.TrimSpace(html.UnescapeString(vm[1]))
		}
		if val == "" {
			continue
		}
		if checkboxCounts[id] == 0 {
			checkboxAllDigits[id] = true
		}
		checkboxCounts[id]++
		if !htmlDigitsRe.MatchString(val) {
			checkboxAllDigits[id] = false
		}
	}
	for id, cnt := range checkboxCounts {
		if cnt == 0 {
			continue
		}
		def := out.CustomFields[id]
		def.ID = id
		def.Multiple = true
		if def.Format == "" && checkboxAllDigits[id] && cnt > 1 {
			def.Format = "user"
		}
		out.CustomFields[id] = def
	}

	out.Users = make(map[int]string)
	seenMention := make(map[int]bool)
	for _, m := range htmlUserLinkRe.FindAllStringSubmatch(text, -1) {
		uid, err := strconv.Atoi(m[1])
		if err != nil || uid <= 0 {
			continue
		}
		rawLabel := stripHTMLText(m[2])
		if rawLabel == "" {
			continue
		}
		hasAt := strings.HasPrefix(rawLabel, "@")
		cleanName := strings.TrimSpace(strings.TrimPrefix(rawLabel, "@"))
		if cleanName != "" && !hasAt {
			if _, exists := out.Users[uid]; !exists {
				out.Users[uid] = cleanName
			}
		} else if cleanName != "" && out.Users[uid] == "" {
			out.Users[uid] = cleanName
		}
		if hasAt && !seenMention[uid] {
			seenMention[uid] = true
			out.MentionUserIDs = append(out.MentionUserIDs, uid)
		}
	}
	if len(out.CoreFields) == 0 {
		out.CoreFields = nil
	}
	if len(out.RequiredCore) == 0 {
		out.RequiredCore = nil
	}
	if len(out.CustomFields) == 0 {
		out.CustomFields = nil
	}
	if len(out.Users) == 0 {
		out.Users = nil
	}
	return out
}

// FetchIssuePageMeta 从同源工单 HTML 页面只读提取表单元数据（核心/自定义字段顺序、必填标星、允许状态）与用户艾特映射。
// 失败或返回非 HTML 时静默返回空结果，不影响常规浏览与编辑。
func (c *Client) FetchIssuePageMeta(ctx context.Context, issueID int) (IssuePageMeta, error) {
	var out IssuePageMeta
	if c == nil || c.base == nil || issueID <= 0 {
		return out, nil
	}
	u := c.base.JoinPath("issues", strconv.Itoa(issueID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return out, nil
	}
	req.Header.Set("X-Redmine-API-Key", c.key)
	req.Header.Set("Accept", "text/html")
	res, err := c.http.Do(req)
	if err != nil {
		return out, nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.Contains(strings.ToLower(res.Header.Get("Content-Type")), "html") {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		return out, nil
	}
	const maxHTML = 4 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, maxHTML))
	if err != nil || len(b) == 0 {
		return out, nil
	}
	text := string(b)
	// 登录页不解析表单元数据
	if strings.Contains(text, `name="password"`) && !strings.Contains(text, `issue_custom_field_values_`) && !strings.Contains(text, `id="issue-form"`) {
		return out, nil
	}
	return parseIssueFormMeta(text), nil
}

func (c *Client) ProjectOptions(ctx context.Context, projectID int) ProjectCatalog {
	var out ProjectCatalog
	if projectID <= 0 {
		return out
	}
	var pd struct {
		Project struct {
			Trackers     []Ref `json:"trackers"`
			Categories   []Ref `json:"issue_categories"`
			CustomFields []Ref `json:"issue_custom_fields"`
		} `json:"project"`
	}
	if c.get(ctx, fmt.Sprintf("projects/%d.json", projectID), url.Values{"include": {"trackers,issue_categories,issue_custom_fields"}}, &pd) == nil {
		out.Trackers = pd.Project.Trackers
		out.Categories = pd.Project.Categories
		out.CustomFields = pd.Project.CustomFields
	}
	var vd struct {
		Versions []versionJSON `json:"versions"`
	}
	if c.get(ctx, fmt.Sprintf("projects/%d/versions.json", projectID), nil, &vd) == nil {
		sortVersionJSON(vd.Versions)
		out.AllVersions = make([]Ref, 0, len(vd.Versions))
		out.Versions = make([]Ref, 0, len(vd.Versions))
		for _, v := range vd.Versions {
			ref := Ref{ID: v.ID, Name: v.Name}
			out.AllVersions = append(out.AllVersions, ref)
			st := strings.ToLower(strings.TrimSpace(v.Status))
			if st == "" || st == "open" {
				out.Versions = append(out.Versions, ref)
			}
		}
	}
	if len(out.Categories) == 0 {
		var cd struct {
			Categories []Ref `json:"issue_categories"`
		}
		if c.get(ctx, fmt.Sprintf("projects/%d/issue_categories.json", projectID), nil, &cd) == nil {
			out.Categories = cd.Categories
		}
	}
	seen := make(map[int]bool)
	for offset := 0; offset < 5000; {
		var md struct {
			Memberships []struct {
				User  Ref `json:"user"`
				Group Ref `json:"group"`
			} `json:"memberships"`
			TotalCount int `json:"total_count"`
		}
		if c.get(ctx, fmt.Sprintf("projects/%d/memberships.json", projectID), url.Values{"limit": {"100"}, "offset": {strconv.Itoa(offset)}}, &md) != nil {
			break
		}
		for _, m := range md.Memberships {
			if m.User.ID > 0 && !seen[m.User.ID] {
				seen[m.User.ID] = true
				out.Members = append(out.Members, m.User)
			}
			if m.Group.ID > 0 && !seen[m.Group.ID] {
				seen[m.Group.ID] = true
				out.Members = append(out.Members, m.Group)
			}
		}
		offset += len(md.Memberships)
		if len(md.Memberships) == 0 || (md.TotalCount > 0 && offset >= md.TotalCount) || (md.TotalCount == 0 && len(md.Memberships) < 100) {
			break
		}
	}
	return out
}

// TrackerFormMeta 获取指定 (projectID, trackerID, preferredStatusID) 的样板工单 HTML 表单与有序字段列表。
// 优先匹配 preferredStatusID 对应的最新工单，未命中时回退任意状态的最新工单。
func (c *Client) TrackerFormMeta(ctx context.Context, projectID, trackerID, preferredStatusID int) (IssuePageMeta, []Ref) {
	var meta IssuePageMeta
	if c == nil || projectID <= 0 || trackerID <= 0 {
		return meta, nil
	}
	var sample Issue
	findSample := func(statusID string) bool {
		var d struct {
			Issues []Issue `json:"issues"`
		}
		if c.get(ctx, "issues.json", url.Values{
			"project_id": {strconv.Itoa(projectID)},
			"tracker_id": {strconv.Itoa(trackerID)},
			"status_id":  {statusID},
			"limit":      {"1"},
			"sort":       {"updated_on:desc"},
		}, &d) != nil || len(d.Issues) == 0 || d.Issues[0].ID <= 0 {
			return false
		}
		sample = d.Issues[0]
		return true
	}
	found := false
	if preferredStatusID > 0 {
		found = findSample(strconv.Itoa(preferredStatusID))
	}
	if !found {
		found = findSample("*")
	}
	if !found {
		return meta, nil
	}

	fieldByID := make(map[int]Ref, len(sample.Fields))
	var fallbackFields []Ref
	for _, f := range sample.Fields {
		if f.ID <= 0 && strings.TrimSpace(f.Name) == "" {
			continue
		}
		ref := Ref{ID: f.ID, Name: f.Name, Multiple: f.Multiple}
		fallbackFields = append(fallbackFields, ref)
		if f.ID > 0 {
			fieldByID[f.ID] = ref
		}
	}

	if parsed, err := c.FetchIssuePageMeta(ctx, sample.ID); err == nil {
		meta = parsed
	}
	if meta.TrackerID == 0 {
		meta.TrackerID = sample.Tracker.ID
	}
	if meta.StatusID == 0 {
		meta.StatusID = sample.Status.ID
	}
	if len(meta.AllowedStatuses) == 0 {
		if det, err := c.Issue(ctx, sample.ID); err == nil && len(det.Allowed) > 0 {
			meta.AllowedStatuses = det.Allowed
		}
	}
	if len(meta.CustomFieldOrder) > 0 {
		ordered := make([]Ref, 0, len(meta.CustomFieldOrder))
		for _, id := range meta.CustomFieldOrder {
			ref := fieldByID[id]
			ref.ID = id
			if def, ok := meta.CustomFields[id]; ok {
				if ref.Name == "" && def.Name != "" {
					ref.Name = def.Name
				}
				if def.Multiple {
					ref.Multiple = true
				}
			}
			if ref.Name == "" {
				continue
			}
			ordered = append(ordered, ref)
		}
		if len(ordered) > 0 {
			return meta, ordered
		}
	}
	return meta, fallbackFields
}

// TrackerCustomFields inspects the latest issue of (projectID, trackerID) to discover
// the exact custom fields enabled for that tracker without extra admin permissions.
func (c *Client) TrackerCustomFields(ctx context.Context, projectID, trackerID int) []Ref {
	_, fields := c.TrackerFormMeta(ctx, projectID, trackerID, 0)
	return fields
}

func (c *Client) WebURL(r Row) string {
	if r.Wiki != "" {
		if r.Project == "" || strings.ContainsAny(r.Project, "/\\") || r.Project == ".." {
			return ""
		}
		return c.base.JoinPath("projects", r.Project, "wiki", r.Wiki).String()
	}
	if r.ID > 0 {
		return c.base.JoinPath("issues", strconv.Itoa(r.ID)).String()
	}
	return ""
}
