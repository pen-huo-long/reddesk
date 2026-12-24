// Package gitlab provides a minimal, same-origin-checked client for GitLab v4 APIs
// plus optional read-only custom MR/test endpoints.
package gitlab

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxGitLabRespBytes = 16 << 20
	maxCustomTestBytes = 8 << 20
)

// StatusError carries the HTTP status code from GitLab or a custom endpoint.
type StatusError struct {
	Code int
	Msg  string
}

func (e StatusError) Error() string {
	if e.Msg != "" {
		return e.Msg
	}
	switch e.Code {
	case http.StatusUnauthorized:
		return "GitLab 认证失败 (401)：请检查个人访问令牌"
	case http.StatusForbidden:
		return "GitLab 权限不足 (403)：令牌可能缺少 api / read_api 权限"
	case http.StatusNotFound:
		return "GitLab 项目或资源未找到 (404)：请检查项目 ID 或访问权限"
	default:
		return fmt.Sprintf("GitLab 响应 HTTP %d", e.Code)
	}
}

// UserRef describes a GitLab user entry returned inside MR payloads.
type UserRef struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
	WebURL   string `json:"web_url"`
}

// MergeRequest models the subset of GitLab v4 Merge Request fields used by RedDesk.
type MergeRequest struct {
	ID                          int       `json:"id"`
	IID                         int       `json:"iid"`
	ProjectID                   int       `json:"project_id"`
	Title                       string    `json:"title"`
	State                       string    `json:"state"`
	Draft                       bool      `json:"draft"`
	SourceBranch                string    `json:"source_branch"`
	TargetBranch                string    `json:"target_branch"`
	WebURL                      string    `json:"web_url"`
	CreatedAt                   string    `json:"created_at"`
	UpdatedAt                   string    `json:"updated_at"`
	MergedAt                    string    `json:"merged_at"`
	Author                      UserRef   `json:"author"`
	Assignee                    *UserRef  `json:"assignee"`
	Assignees                   []UserRef `json:"assignees"`
	Reviewers                   []UserRef `json:"reviewers"`
	UserNotesCount              int       `json:"user_notes_count"`
	BlockingDiscussionsResolved bool      `json:"blocking_discussions_resolved"`
	HeadPipeline                *Pipeline `json:"head_pipeline,omitempty"`
	References                  struct {
		Full string `json:"full"`
	} `json:"references"`
	MyAuthored bool `json:"-"`
	MyAssigned bool `json:"-"`
	MyReviewer bool `json:"-"`
}

// ProjectPath returns the namespace/project portion before "!" in references.full.
func (mr MergeRequest) ProjectPath() string {
	if mr.References.Full == "" {
		return ""
	}
	if p, _, ok := strings.Cut(mr.References.Full, "!"); ok {
		return p
	}
	return mr.References.Full
}

// PrimaryAssigneeName returns the first assignee's display name or empty string.
func (mr MergeRequest) PrimaryAssigneeName() string {
	if mr.Assignee != nil && strings.TrimSpace(mr.Assignee.Name) != "" {
		return mr.Assignee.Name
	}
	for _, a := range mr.Assignees {
		if strings.TrimSpace(a.Name) != "" {
			return a.Name
		}
	}
	return ""
}

// AssigneeNames joins all assignee names with ", ", or returns "" when unassigned.
func (mr MergeRequest) AssigneeNames() string {
	if mr.Assignee != nil && strings.TrimSpace(mr.Assignee.Name) != "" {
		return mr.Assignee.Name
	}
	var names []string
	for _, a := range mr.Assignees {
		if n := strings.TrimSpace(a.Name); n != "" {
			names = append(names, n)
		}
	}
	return strings.Join(names, ", ")
}

// ReviewerNames joins all reviewer names with ", ", or returns "" when empty.
func (mr MergeRequest) ReviewerNames() string {
	var names []string
	for _, r := range mr.Reviewers {
		if n := strings.TrimSpace(r.Name); n != "" {
			names = append(names, n)
		}
	}
	return strings.Join(names, ", ")
}

// Pipeline models a standard GitLab v4 pipeline summary.
type Pipeline struct {
	ID        int    `json:"id"`
	IID       int    `json:"iid"`
	Status    string `json:"status"`
	Ref       string `json:"ref"`
	Source    string `json:"source"`
	WebURL    string `json:"web_url"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// TestVariable is a key/value entry inside a custom test job record.
type TestVariable struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// TestJob models a record returned by an optional custom autotest jobs endpoint.
type TestJob struct {
	ID               int    `json:"id"`
	Status           string `json:"status"`
	GitLabPipelineID int    `json:"gitlab_pipeline_id"`
	CreationTime     string `json:"creation_time"`
	User             struct {
		FirstName string `json:"firstname"`
		LastName  string `json:"lastname"`
		Name      string `json:"name"`
	} `json:"user"`
	Variables []TestVariable `json:"variables"`
}

// Variable returns the value for key inside TestJob.Variables.
func (j TestJob) Variable(key string) string {
	for _, v := range j.Variables {
		if v.Key == key {
			return v.Value
		}
	}
	return ""
}

// FormatResources mirrors redmine-branch-mr.js resource formatting.
func (j TestJob) FormatResources() string {
	if grp := strings.TrimSpace(j.Variable("RESOURCES_GROUP")); grp != "" {
		parts := strings.Split(grp, ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return strings.Join(DedupeStrings(parts), "、")
	}
	if res := strings.TrimSpace(j.Variable("RESOURCE")); res != "" {
		var out []string
		for _, item := range strings.Split(res, ",") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			segs := strings.Split(item, "-")
			for l, r := 0, len(segs)-1; l < r; l, r = l+1, r-1 {
				segs[l], segs[r] = segs[r], segs[l]
			}
			out = append(out, strings.Join(segs, ":"))
		}
		return strings.Join(out, "、")
	}
	return ""
}

// FormatExtraInfo combines STORAGE_POOL_TYPES / TESTCASE_PRIORITY / CATALOG_DB_TYPE.
func (j TestJob) FormatExtraInfo() string {
	var parts []string
	for _, k := range []string{"STORAGE_POOL_TYPES", "TESTCASE_PRIORITY", "CATALOG_DB_TYPE"} {
		if v := strings.TrimSpace(j.Variable(k)); v != "" {
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, " / ")
}

// UserDisplay returns LastName+FirstName when available, else Name.
func (j TestJob) UserDisplay() string {
	if full := strings.TrimSpace(j.User.LastName + j.User.FirstName); full != "" {
		return full
	}
	return strings.TrimSpace(j.User.Name)
}

// Client executes read-only requests against one GitLab instance and optional custom endpoints.
type Client struct {
	requests             chan struct{}
	cfg                  Config
	base                 *url.URL
	customMRURL          *url.URL
	customTestURL        *url.URL
	token                string
	http                 *http.Client
	projMu               sync.Mutex
	resolvedProjects     map[string]string
	resolvedProjectPaths map[string]string
	currentUsername      string
	etags                map[string]string
}

func parseHTTPSURL(raw, field string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%s 必须是有效的 HTTPS 地址（不含查询参数或凭据）", field)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u, nil
}

func parseHTTPOrHTTPSURL(raw, field string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, fmt.Errorf("%s 必须是有效的 HTTP/HTTPS 地址", field)
	}
	return u, nil
}

// ValidateConfig checks URL rules without constructing network resources.
func ValidateConfig(cfg Config) error {
	if !cfg.Enabled() {
		return errors.New("请填写 GitLab 实例地址或自定义 MR 接口地址")
	}
	if strings.TrimSpace(cfg.URL) != "" {
		if _, err := parseHTTPSURL(cfg.URL, "GitLab 实例地址"); err != nil {
			return err
		}
	}
	if strings.TrimSpace(cfg.CustomMRURL) != "" {
		if _, err := parseHTTPSURL(cfg.CustomMRURL, "自定义 MR 接口地址"); err != nil {
			return err
		}
	}
	if strings.TrimSpace(cfg.CustomTestURL) != "" {
		if _, err := parseHTTPOrHTTPSURL(cfg.CustomTestURL, "自定义测试接口地址"); err != nil {
			return err
		}
	}
	return nil
}

// New validates cfg and creates a Client with redirects disabled.
func New(cfg Config, token string) (*Client, error) {
	if err := ValidateConfig(cfg); err != nil {
		return nil, err
	}
	token = strings.TrimSpace(token)
	if strings.ContainsAny(token, "\r\n") {
		return nil, errors.New("GitLab 令牌包含非法字符")
	}
	c := &Client{
		requests: make(chan struct{}, 6),
		cfg:      cfg,
		token:    token,
		http: &http.Client{
			Timeout:       15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		resolvedProjects:     make(map[string]string),
		resolvedProjectPaths: make(map[string]string),
		etags:                make(map[string]string),
	}
	if strings.TrimSpace(cfg.URL) != "" {
		u, err := parseHTTPSURL(cfg.URL, "GitLab 实例地址")
		if err != nil {
			return nil, err
		}
		c.base = u
	}
	if strings.TrimSpace(cfg.CustomMRURL) != "" {
		u, err := parseHTTPSURL(cfg.CustomMRURL, "自定义 MR 接口地址")
		if err != nil {
			return nil, err
		}
		c.customMRURL = u
	}
	if strings.TrimSpace(cfg.CustomTestURL) != "" {
		u, err := parseHTTPOrHTTPSURL(cfg.CustomTestURL, "自定义测试接口地址")
		if err != nil {
			return nil, err
		}
		c.customTestURL = u
	}
	return c, nil
}

// Config returns a copy of the client's configuration.
func (c *Client) Config() Config { return c.cfg }

func sameOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

func (c *Client) doGet(ctx context.Context, target *url.URL, sendToken bool, limit int64) ([]byte, error) {
	body, _, err := c.doGetConditional(ctx, target, sendToken, limit, false)
	return body, err
}

func (c *Client) doGetConditional(ctx context.Context, target *url.URL, sendToken bool, limit int64, useETag bool) ([]byte, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, false, errors.New("无效请求地址")
	}
	req.Header.Set("Accept", "application/json")
	if sendToken && c.token != "" {
		req.Header.Set("PRIVATE-TOKEN", c.token)
	}
	key := target.String()
	if useETag {
		c.projMu.Lock()
		tag := c.etags[key]
		c.projMu.Unlock()
		if tag != "" {
			req.Header.Set("If-None-Match", tag)
		}
	}
	select {
	case c.requests <- struct{}{}:
		defer func() { <-c.requests }()
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		var cert x509.UnknownAuthorityError
		if errors.As(err, &cert) {
			return nil, false, errors.New("GitLab 服务器证书不受信任")
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, false, errors.New("GitLab 请求超时，请重试")
		}
		return nil, false, errors.New("无法连接 GitLab，请检查网络或地址")
	}
	defer res.Body.Close()
	if useETag && res.StatusCode == http.StatusNotModified {
		return nil, true, nil
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, false, StatusError{Code: res.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(body)) > limit {
		return nil, false, errors.New("读取响应失败或超过大小限制")
	}
	if useETag {
		if tag := strings.TrimSpace(res.Header.Get("ETag")); tag != "" {
			c.projMu.Lock()
			if c.etags == nil || len(c.etags) >= 256 {
				c.etags = make(map[string]string)
			}
			c.etags[key] = tag
			c.projMu.Unlock()
		}
	}
	return body, false, nil
}

func decodeList[T any](body []byte) ([]T, error) {
	trimmed := strings.TrimSpace(string(body))
	if strings.HasPrefix(trimmed, "[") {
		var list []T
		if err := json.Unmarshal(body, &list); err != nil {
			return nil, errors.New("响应 JSON 格式不符合预期")
		}
		return list, nil
	}
	var env struct {
		Rows             []T    `json:"rows"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, errors.New("响应 JSON 格式不符合预期")
	}
	if env.ErrorDescription != "" {
		return nil, errors.New(env.ErrorDescription)
	}
	return env.Rows, nil
}

func (c *Client) apiURL(path string, q url.Values) *url.URL {
	u := *c.base
	u.Path = strings.TrimRight(c.base.Path, "/") + path
	u.RawPath = ""
	if q != nil {
		u.RawQuery = q.Encode()
	}
	return &u
}

func isNumericID(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ResolveProject resolves a short project name (e.g. "demo-core") to its numeric GitLab project ID.
// Numeric IDs and namespace paths containing "/" are returned as-is.
func (c *Client) ResolveProject(ctx context.Context, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || isNumericID(raw) || strings.Contains(raw, "/") {
		return raw, nil
	}
	key := strings.ToLower(raw)
	c.projMu.Lock()
	if id, ok := c.resolvedProjects[key]; ok {
		c.projMu.Unlock()
		return id, nil
	}
	c.projMu.Unlock()
	if c.base == nil {
		return raw, nil
	}
	q := url.Values{
		"search":   {raw},
		"simple":   {"true"},
		"per_page": {"50"},
	}
	body, err := c.doGet(ctx, c.apiURL("/api/v4/projects", q), true, maxGitLabRespBytes)
	if err != nil {
		return "", err
	}
	var projects []struct {
		ID                int    `json:"id"`
		Name              string `json:"name"`
		Path              string `json:"path"`
		PathWithNamespace string `json:"path_with_namespace"`
	}
	if err := json.Unmarshal(body, &projects); err != nil {
		return "", errors.New("无法解析 GitLab 项目搜索结果")
	}
	bestID := 0
	bestPath := ""
	pickBetter := func(id int, p string) {
		if id > 0 && (bestID == 0 || id < bestID) {
			bestID = id
			bestPath = p
		}
	}
	// 1. 优先精确匹配 path
	for _, p := range projects {
		if strings.EqualFold(p.Path, raw) {
			pickBetter(p.ID, p.PathWithNamespace)
		}
	}
	// 2. 其次精确匹配 name
	if bestID == 0 {
		for _, p := range projects {
			if strings.EqualFold(p.Name, raw) {
				pickBetter(p.ID, p.PathWithNamespace)
			}
		}
	}
	// 3. 若总共只返回 1 条则直接采用
	if bestID == 0 && len(projects) == 1 && projects[0].ID > 0 {
		bestID = projects[0].ID
		bestPath = projects[0].PathWithNamespace
	}
	if bestID == 0 {
		return "", fmt.Errorf("未找到名为 %q 的 GitLab 项目，请尝试填写完整路径（如 group/%s）或项目 ID", raw, raw)
	}
	idStr := strconv.Itoa(bestID)
	c.projMu.Lock()
	if c.resolvedProjects == nil {
		c.resolvedProjects = make(map[string]string)
	}
	if c.resolvedProjectPaths == nil {
		c.resolvedProjectPaths = make(map[string]string)
	}
	c.resolvedProjects[key] = idStr
	if bestPath != "" {
		c.resolvedProjectPaths[idStr] = bestPath
	}
	c.projMu.Unlock()
	return idStr, nil
}

func (c *Client) cachedProjectDisplay(id string) string {
	c.projMu.Lock()
	defer c.projMu.Unlock()
	if p := c.resolvedProjectPaths[id]; p != "" {
		return fmt.Sprintf("%s (#%s)", p, id)
	}
	return "#" + id
}

// TestConnection verifies connectivity and returns a short status message.
func (c *Client) TestConnection(ctx context.Context) (string, error) {
	if c.base == nil {
		if c.customMRURL != nil {
			u := *c.customMRURL
			q := u.Query()
			q.Set("per_page", "1")
			u.RawQuery = q.Encode()
			body, err := c.doGet(ctx, &u, sameOrigin(c.base, c.customMRURL), maxGitLabRespBytes)
			if err != nil {
				return "", err
			}
			if _, err := decodeList[MergeRequest](body); err != nil {
				return "", err
			}
			return "自定义 MR 接口连接成功", nil
		}
		return "", errors.New("未配置 GitLab 实例地址")
	}
	if c.token != "" {
		body, err := c.doGet(ctx, c.apiURL("/api/v4/user", nil), true, maxGitLabRespBytes)
		if err != nil {
			return "", err
		}
		var u UserRef
		if err := json.Unmarshal(body, &u); err != nil {
			return "", errors.New("无法解析 GitLab 用户信息")
		}
		msg := "GitLab 连接成功"
		if u.Name != "" {
			msg = fmt.Sprintf("连接成功：%s (%s)", u.Name, u.Username)
		}
		if def := strings.TrimSpace(c.cfg.DefaultProject); def != "" {
			resolved, rerr := c.ResolveProject(ctx, def)
			if rerr != nil {
				return "", rerr
			}
			msg += " · 项目 " + c.cachedProjectDisplay(resolved)
		}
		return msg, nil
	}
	if p := strings.TrimSpace(c.cfg.DefaultProject); p != "" {
		resolved, rerr := c.ResolveProject(ctx, p)
		if rerr != nil {
			return "", rerr
		}
		body, err := c.doGet(ctx, c.apiURL("/api/v4/projects/"+url.PathEscape(resolved), nil), false, maxGitLabRespBytes)
		if err != nil {
			return "", err
		}
		var proj struct {
			PathWithNamespace string `json:"path_with_namespace"`
		}
		if err := json.Unmarshal(body, &proj); err == nil && proj.PathWithNamespace != "" {
			return "连接成功（匿名）：" + proj.PathWithNamespace, nil
		}
		return "GitLab 连接成功（匿名访问）", nil
	}
	return "", errors.New("未填写令牌时请至少指定一个默认项目以测试连接")
}

// BranchMergeRequests fetches merge requests whose source branch matches parsed.BranchName.
func (c *Client) BranchMergeRequests(ctx context.Context, parsed ParsedBranch) ([]MergeRequest, error) {
	mrs, _, err := c.branchMergeRequests(ctx, parsed, false)
	return mrs, err
}

// BranchMergeRequestsIfModified uses ETag/If-None-Match to skip unchanged MR lists.
func (c *Client) BranchMergeRequestsIfModified(ctx context.Context, parsed ParsedBranch) ([]MergeRequest, bool, error) {
	return c.branchMergeRequests(ctx, parsed, true)
}

func (c *Client) branchMergeRequests(ctx context.Context, parsed ParsedBranch, useETag bool) ([]MergeRequest, bool, error) {
	projRef := strings.TrimSpace(parsed.ProjectID)
	if projRef == "" {
		projRef = strings.TrimSpace(parsed.ProjectAlias)
	}
	if c.customMRURL != nil {
		u := *c.customMRURL
		q := u.Query()
		q.Set("scope", "all")
		q.Set("source_branch", parsed.BranchName)
		if projRef != "" {
			if c.base != nil {
				if resolved, err := c.ResolveProject(ctx, projRef); err == nil && resolved != "" {
					projRef = resolved
				}
			}
			q.Set("project_id", projRef)
		}
		u.RawQuery = q.Encode()
		body, notMod, err := c.doGetConditional(ctx, &u, sameOrigin(c.base, c.customMRURL), maxGitLabRespBytes, useETag)
		if err != nil {
			return nil, false, err
		}
		if notMod {
			return nil, false, nil
		}
		mrs, decErr := decodeList[MergeRequest](body)
		return mrs, decErr == nil, decErr
	}
	if c.base == nil {
		return nil, false, errors.New("未配置 GitLab 实例地址")
	}
	q := url.Values{
		"scope":         {"all"},
		"source_branch": {parsed.BranchName},
		"per_page":      {"50"},
	}
	if projRef != "" {
		resolved, err := c.ResolveProject(ctx, projRef)
		if err != nil {
			return nil, false, err
		}
		body, notMod, err := c.doGetConditional(ctx, c.apiURL("/api/v4/projects/"+url.PathEscape(resolved)+"/merge_requests", q), true, maxGitLabRespBytes, useETag)
		if err != nil {
			return nil, false, err
		}
		if notMod {
			return nil, false, nil
		}
		mrs, decErr := decodeList[MergeRequest](body)
		return mrs, decErr == nil, decErr
	}
	if def := strings.TrimSpace(c.cfg.DefaultProject); def != "" {
		resolved, rerr := c.ResolveProject(ctx, def)
		if rerr == nil && resolved != "" {
			body, notMod, err := c.doGetConditional(ctx, c.apiURL("/api/v4/projects/"+url.PathEscape(resolved)+"/merge_requests", q), true, maxGitLabRespBytes, useETag)
			if err == nil {
				if notMod {
					return nil, false, nil
				}
				mrs, decErr := decodeList[MergeRequest](body)
				if decErr != nil {
					return nil, false, decErr
				}
				if len(mrs) > 0 {
					return mrs, true, nil
				}
			} else if se, ok := err.(StatusError); ok && (se.Code == http.StatusUnauthorized || se.Code == http.StatusForbidden) {
				return nil, false, err
			}
		} else if se, ok := rerr.(StatusError); ok && (se.Code == http.StatusUnauthorized || se.Code == http.StatusForbidden) {
			return nil, false, rerr
		}
	}
	body, notMod, err := c.doGetConditional(ctx, c.apiURL("/api/v4/merge_requests", q), true, maxGitLabRespBytes, useETag)
	if err != nil {
		return nil, false, err
	}
	if notMod {
		return nil, false, nil
	}
	mrs, decErr := decodeList[MergeRequest](body)
	return mrs, decErr == nil, decErr
}

// IssueMergeRequests searches MRs matching issueID in source_branch, then filters to whole-word matches.
func (c *Client) IssueMergeRequests(ctx context.Context, issueID int) ([]MergeRequest, error) {
	if c.base == nil {
		return nil, errors.New("未配置 GitLab 实例地址，无法按工单号搜索 MR")
	}
	idStr := fmt.Sprintf("%d", issueID)
	q := url.Values{
		"search":     {idStr},
		"in":         {"source_branch"},
		"per_page":   {"50"},
		"with_stats": {"true"},
	}
	path := "/api/v4/merge_requests"
	if def := strings.TrimSpace(c.cfg.DefaultProject); def != "" {
		resolved, err := c.ResolveProject(ctx, def)
		if err != nil {
			return nil, err
		}
		path = "/api/v4/projects/" + url.PathEscape(resolved) + "/merge_requests"
	} else {
		q.Set("scope", "all")
	}
	body, err := c.doGet(ctx, c.apiURL(path, q), true, maxGitLabRespBytes)
	if err != nil {
		return nil, err
	}
	mrs, err := decodeList[MergeRequest](body)
	if err != nil {
		return nil, err
	}
	var out []MergeRequest
	for _, mr := range mrs {
		if MatchIssueInBranch(mr.SourceBranch, issueID) {
			out = append(out, mr)
		}
	}
	return out, nil
}

// MergeRequestLatestPipeline fetches the latest pipeline associated with an MR IID.
func (c *Client) MergeRequestLatestPipeline(ctx context.Context, projectID, mrIID int) (*Pipeline, error) {
	if c.base == nil || projectID <= 0 || mrIID <= 0 {
		return nil, nil
	}
	q := url.Values{
		"per_page": {"1"},
	}
	path := fmt.Sprintf("/api/v4/projects/%d/merge_requests/%d/pipelines", projectID, mrIID)
	body, err := c.doGet(ctx, c.apiURL(path, q), true, maxGitLabRespBytes)
	if err != nil {
		return nil, err
	}
	pipes, err := decodeList[Pipeline](body)
	if err != nil {
		return nil, err
	}
	if len(pipes) == 0 {
		return nil, nil
	}
	p := pipes[0]
	return &p, nil
}

// BranchPipelines queries standard GitLab pipelines for a branch ref.
func (c *Client) BranchPipelines(ctx context.Context, parsed ParsedBranch) ([]Pipeline, error) {
	if c.base == nil {
		return nil, nil
	}
	proj := strings.TrimSpace(parsed.ProjectID)
	if proj == "" {
		proj = strings.TrimSpace(parsed.ProjectAlias)
	}
	if proj == "" {
		proj = strings.TrimSpace(c.cfg.DefaultProject)
	}
	if proj == "" {
		return nil, nil
	}
	resolved, err := c.ResolveProject(ctx, proj)
	if err != nil {
		return nil, err
	}
	q := url.Values{
		"ref":      {parsed.BranchName},
		"per_page": {"10"},
	}
	body, err := c.doGet(ctx, c.apiURL("/api/v4/projects/"+url.PathEscape(resolved)+"/pipelines", q), true, maxGitLabRespBytes)
	if err != nil {
		return nil, err
	}
	return decodeList[Pipeline](body)
}

func (c *Client) currentUserUsername(ctx context.Context) (string, error) {
	c.projMu.Lock()
	if c.currentUsername != "" {
		u := c.currentUsername
		c.projMu.Unlock()
		return u, nil
	}
	c.projMu.Unlock()
	if c.base == nil || c.token == "" {
		return "", errors.New("需要配置 GitLab 地址与个人访问令牌")
	}
	body, err := c.doGet(ctx, c.apiURL("/api/v4/user", nil), true, maxGitLabRespBytes)
	if err != nil {
		return "", err
	}
	var u UserRef
	if err := json.Unmarshal(body, &u); err != nil || strings.TrimSpace(u.Username) == "" {
		return "", errors.New("无法解析 GitLab 当前用户名")
	}
	c.projMu.Lock()
	c.currentUsername = strings.TrimSpace(u.Username)
	name := c.currentUsername
	c.projMu.Unlock()
	return name, nil
}

// MyMergeRequests fetches opened merge requests related to the current token owner.
// scope may be "", "assigned", "authored", or "reviewer".
func (c *Client) MyMergeRequests(ctx context.Context, scope string) ([]MergeRequest, error) {
	mrs, _, err := c.myMergeRequests(ctx, scope, false)
	return mrs, err
}

// MyMergeRequestsIfModified uses ETag/If-None-Match to skip unchanged "my MR" lists.
func (c *Client) MyMergeRequestsIfModified(ctx context.Context, scope string) ([]MergeRequest, bool, error) {
	return c.myMergeRequests(ctx, scope, true)
}

func (c *Client) myMergeRequests(ctx context.Context, scope string, useETag bool) ([]MergeRequest, bool, error) {
	if c.base == nil {
		return nil, false, errors.New("未配置 GitLab 实例地址")
	}
	fetch := func(q url.Values) ([]MergeRequest, bool, error) {
		body, notMod, err := c.doGetConditional(ctx, c.apiURL("/api/v4/merge_requests", q), true, maxGitLabRespBytes, useETag)
		if err != nil {
			return nil, false, err
		}
		if notMod {
			return nil, false, nil
		}
		list, decErr := decodeList[MergeRequest](body)
		return list, decErr == nil, decErr
	}
	baseQ := func(sc string) url.Values {
		return url.Values{
			"state":    {"opened"},
			"scope":    {sc},
			"order_by": {"updated_at"},
			"sort":     {"desc"},
			"per_page": {"50"},
		}
	}
	applyRole := func(list []MergeRequest, role string) {
		for i := range list {
			switch role {
			case "assigned":
				list[i].MyAssigned = true
			case "authored":
				list[i].MyAuthored = true
			case "reviewer":
				list[i].MyReviewer = true
			}
		}
	}
	switch strings.TrimSpace(scope) {
	case "assigned":
		list, changed, err := fetch(baseQ("assigned_to_me"))
		applyRole(list, "assigned")
		return list, changed, err
	case "authored":
		list, changed, err := fetch(baseQ("created_by_me"))
		applyRole(list, "authored")
		return list, changed, err
	case "reviewer":
		user, err := c.currentUserUsername(ctx)
		if err != nil {
			return nil, false, err
		}
		q := baseQ("all")
		q.Set("reviewer_username", user)
		list, changed, err := fetch(q)
		applyRole(list, "reviewer")
		return list, changed, err
	}

	type roleList struct {
		role string
		list []MergeRequest
	}
	var mu sync.Mutex
	var anyChanged bool
	var firstErr error
	var wg sync.WaitGroup
	var subLists []roleList
	add := func(role string, list []MergeRequest, changed bool, err error) {
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return
		}
		if changed {
			anyChanged = true
			applyRole(list, role)
			subLists = append(subLists, roleList{role: role, list: list})
		}
	}
	for _, item := range []struct{ role, sc string }{
		{"assigned", "assigned_to_me"},
		{"authored", "created_by_me"},
	} {
		wg.Add(1)
		go func(role, s string) {
			defer wg.Done()
			list, changed, err := fetch(baseQ(s))
			add(role, list, changed, err)
		}(item.role, item.sc)
	}
	if user, err := c.currentUserUsername(ctx); err == nil && user != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q := baseQ("all")
			q.Set("reviewer_username", user)
			list, changed, rerr := fetch(q)
			add("reviewer", list, changed, rerr)
		}()
	}
	wg.Wait()
	if !anyChanged {
		if firstErr != nil {
			return nil, false, firstErr
		}
		return nil, false, nil
	}
	// If using ETag and at least one sub-query changed, refetch full list so unchanged scopes are not dropped.
	if useETag {
		out, err := c.MyMergeRequests(ctx, scope)
		return out, err == nil, err
	}
	merged := make(map[int]MergeRequest)
	for _, sub := range subLists {
		for _, mr := range sub.list {
			if mr.ID <= 0 {
				continue
			}
			if prev, exists := merged[mr.ID]; exists {
				mr.MyAuthored = mr.MyAuthored || prev.MyAuthored
				mr.MyAssigned = mr.MyAssigned || prev.MyAssigned
				mr.MyReviewer = mr.MyReviewer || prev.MyReviewer
			}
			merged[mr.ID] = mr
		}
	}
	out := make([]MergeRequest, 0, len(merged))
	for _, mr := range merged {
		out = append(out, mr)
	}
	SortMRsByTime(out, "updated_at", false)
	return out, true, nil
}

// CustomTestJobs queries the optional read-only custom test endpoint without sending any credentials.
func (c *Client) CustomTestJobs(ctx context.Context, branches []string) ([]TestJob, error) {
	if c.customTestURL == nil || len(branches) == 0 {
		return nil, nil
	}
	filter := strings.TrimSpace(c.cfg.CustomTestProjectFilter)
	var filtered []string
	for _, br := range branches {
		br = strings.TrimSpace(br)
		if br == "" {
			continue
		}
		if filter != "" && strings.Contains(br, ":") && !strings.HasPrefix(br, filter+":") {
			continue
		}
		filtered = append(filtered, br)
	}
	if len(filtered) == 0 {
		return nil, nil
	}
	u := *c.customTestURL
	q := u.Query()
	q.Set("var."+c.cfg.BranchVar(), strings.Join(filtered, ","))
	u.RawQuery = q.Encode()
	body, err := c.doGet(ctx, &u, false, maxCustomTestBytes)
	if err != nil {
		return nil, err
	}
	return decodeList[TestJob](body)
}
