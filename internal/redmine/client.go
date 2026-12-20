// Package redmine provides API access to a single Redmine instance.
package redmine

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
	"time"
)

type Client struct {
	base *url.URL
	key  string
	http *http.Client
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
	return &Client{u, key, &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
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
}

type Relation struct {
	From    int    `json:"issue_id"`
	To      int    `json:"issue_to_id"`
	Kind    string `json:"relation_type"`
	Subject string `json:"-"`
	Status  string `json:"-"`
	Tracker string `json:"-"`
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
	Watchers, Children                                           []Ref
	Allowed                                                      []Ref `json:"allowed_statuses"`
	Relations                                                    []Relation
	Journals                                                     []struct {
		ID      int
		User    Ref
		Created string `json:"created_on"`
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
}

type User struct {
	ID                         int
	Login, Firstname, Lastname string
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
	e := c.get(ctx, fmt.Sprintf("issues/%d.json", id), url.Values{"include": {"journals,attachments,relations,children,watchers,allowed_statuses,changesets"}}, &d)
	if e == nil && d.Issue.ID != id {
		e = errors.New("详情编号不匹配")
	}
	if e == nil {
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
	for i := range issue.Relations {
		other := issue.Relations[i].To
		if other == issue.ID {
			other = issue.Relations[i].From
		}
		if item, ok := byID[other]; ok {
			issue.Relations[i].Subject = item.Subject
			issue.Relations[i].Status = item.Status.Name
			issue.Relations[i].Tracker = item.Tracker.Name
		}
	}
}

type Wiki struct {
	Attachments []Attachment
	Title, Text string
	Version     int
	Author      Ref
	Updated     string `json:"updated_on"`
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
	return d.Page, e
}

type Catalog struct {
	Projects, Trackers, Priorities, Statuses, Activities []Ref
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
	return a
}

type ProjectCatalog struct {
	Versions   []Ref
	Categories []Ref
	Members    []Ref
}

func (c *Client) ProjectOptions(ctx context.Context, projectID int) ProjectCatalog {
	var out ProjectCatalog
	if projectID <= 0 {
		return out
	}
	var vd struct {
		Versions []Ref `json:"versions"`
	}
	if c.get(ctx, fmt.Sprintf("projects/%d/versions.json", projectID), nil, &vd) == nil {
		out.Versions = vd.Versions
	}
	var cd struct {
		Categories []Ref `json:"issue_categories"`
	}
	if c.get(ctx, fmt.Sprintf("projects/%d/issue_categories.json", projectID), nil, &cd) == nil {
		out.Categories = cd.Categories
	}
	var md struct {
		Memberships []struct {
			User Ref `json:"user"`
		} `json:"memberships"`
	}
	if c.get(ctx, fmt.Sprintf("projects/%d/memberships.json", projectID), url.Values{"limit": {"100"}}, &md) == nil {
		seen := make(map[int]bool)
		for _, m := range md.Memberships {
			if m.User.ID > 0 && !seen[m.User.ID] {
				seen[m.User.ID] = true
				out.Members = append(out.Members, m.User)
			}
		}
	}
	return out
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
