package redmine

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type Query struct {
	Text                               string
	Project, Status, Tracker, Priority int // Status -1 means open, -2 means closed.
	Mine, Wiki, Titles                 bool
}

type Row struct {
	ID                                                int
	Title, Project, Kind, State, Owner, Updated, Wiki string
}

func (r Row) Key() string {
	if r.Wiki != "" {
		return r.Project + "/" + r.Wiki
	}
	return strconv.Itoa(r.ID)
}

func summary(x Issue) Row {
	return Row{ID: x.ID, Title: x.Subject, Project: x.Project.Name, Kind: x.Tracker.Name, State: x.Status.Name, Owner: x.Assignee.Name, Updated: x.Updated}
}

type Page struct {
	Rows        []Row
	Next, Total int
	More        bool
}

type pageMeta struct {
	Total  int `json:"total_count"`
	Offset int
}

func (m pageMeta) page(off, n int) (Page, error) {
	if m.Offset != off || n == 0 && off < m.Total {
		return Page{}, errors.New("分页未前进，请刷新查询")
	}
	return Page{Next: off + n, Total: m.Total, More: off+n < m.Total}, nil
}

func (c *Client) parseLink(raw string) (Row, bool) {
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Host != "" && !strings.EqualFold(u.Host, c.base.Host) || u.Scheme != "" && u.Scheme != "https" {
		return Row{}, false
	}
	prefix := c.base.Path + "/"
	if !strings.HasPrefix(u.Path, prefix) {
		return Row{}, false
	}
	// Some reverse proxies repeat the installation prefix in search links.
	path := strings.TrimPrefix(u.Path, prefix)
	if c.base.Path != "" && !strings.HasPrefix(path, "projects/") && !strings.HasPrefix(path, "issues/") {
		path = strings.TrimPrefix(path, strings.TrimPrefix(prefix, "/"))
	}
	parts := strings.Split(strings.TrimSuffix(path, "/"), "/")
	if len(parts) == 2 && parts[0] == "issues" {
		id, e := strconv.Atoi(parts[1])
		return Row{ID: id}, e == nil && id > 0
	}
	if len(parts) == 4 && parts[0] == "projects" && parts[2] == "wiki" && parts[3] != "" {
		return Row{Title: parts[3], Kind: "Wiki", Project: parts[1], Wiki: parts[3]}, true
	}
	return Row{}, false
}

func (q Query) params(offset int) url.Values {
	v := url.Values{"offset": {strconv.Itoa(offset)}, "limit": {"50"}, "sort": {"updated_on:desc,id:desc"}, "status_id": {"*"}}
	switch q.Status {
	case -1:
		v.Set("status_id", "open")
	case -2:
		v.Set("status_id", "closed")
	}
	for k, id := range map[string]int{"project_id": q.Project, "tracker_id": q.Tracker, "priority_id": q.Priority, "status_id": q.Status} {
		if id > 0 {
			v.Set(k, strconv.Itoa(id))
		}
	}
	if q.Mine {
		v.Set("assigned_to_id", "me")
	}
	return v
}

func (c *Client) Search(ctx context.Context, q Query, offset int) (Page, error) {
	term := strings.TrimSpace(q.Text)
	if strings.Contains(term, "://") {
		r, ok := c.parseLink(term)
		if !ok {
			return Page{}, errors.New("仅支持当前实例的工单或 Wiki 链接")
		}
		if r.Wiki != "" {
			return Page{Rows: []Row{r}, Total: 1, Next: 1}, nil
		}
		term = "#" + strconv.Itoa(r.ID)
	}
	if id, e := strconv.Atoi(strings.TrimPrefix(term, "#")); e == nil && id > 0 && (!q.Wiki || strings.HasPrefix(term, "#")) {
		x, e := c.Issue(ctx, id)
		if e != nil {
			return Page{}, e
		}
		return Page{Rows: []Row{summary(x)}, Total: 1, Next: 1}, nil
	}
	if term == "" {
		if q.Wiki {
			if q.Project == 0 {
				return Page{}, errors.New("请输入 Wiki 关键词，或在筛选中选择项目浏览目录")
			}
			return c.wikiIndex(ctx, q.Project)
		}
		return c.issues(ctx, q.params(offset), offset)
	}
	path := "search.json"
	if q.Project > 0 {
		path = fmt.Sprintf("projects/%d/search.json", q.Project)
	}
	v := url.Values{"q": {term}, "offset": {strconv.Itoa(offset)}, "limit": {"30"}, "all_words": {"1"}}
	if q.Wiki {
		v.Set("wiki_pages", "1")
	} else {
		v.Set("issues", "1")
	}
	if q.Titles {
		v.Set("titles_only", "1")
	}
	var d struct {
		pageMeta
		Results []struct{ URL, Title, Datetime string }
	}
	if e := c.get(ctx, path, v, &d); e != nil {
		return Page{}, e
	}
	p, e := d.page(offset, len(d.Results))
	if e != nil {
		return Page{}, e
	}
	var ids []string
	for _, hit := range d.Results {
		r, ok := c.parseLink(hit.URL)
		if !ok || q.Wiki != (r.Wiki != "") {
			return Page{}, errors.New("搜索结果路径与类型不符，无法安全定位")
		}
		if q.Wiki {
			r.Updated = hit.Datetime
			p.Rows = append(p.Rows, r)
		} else {
			ids = append(ids, r.Key())
		}
	}
	if d.Results == nil {
		return Page{}, errors.New("缺少搜索结果字段")
	}
	if len(ids) == 0 {
		return p, nil
	}
	// Use the structured issues endpoint to apply the same filters to full-text results.
	params := q.params(0)
	params.Set("issue_id", strings.Join(ids, ","))
	byID := map[string]Row{}
	for off := 0; ; {
		params.Set("offset", strconv.Itoa(off))
		part, e := c.issues(ctx, params, off)
		if e != nil {
			return Page{}, e
		}
		for _, r := range part.Rows {
			byID[r.Key()] = r
		}
		if !part.More {
			break
		}
		if part.Next >= len(ids) {
			return Page{}, errors.New("服务器未按工单编号过滤")
		}
		off = part.Next
	}
	for _, id := range ids {
		if r, ok := byID[id]; ok {
			p.Rows = append(p.Rows, r)
		}
	}
	return p, nil
}

func (c *Client) issues(ctx context.Context, v url.Values, off int) (Page, error) {
	var d struct {
		pageMeta
		Issues []Issue
	}
	if e := c.get(ctx, "issues.json", v, &d); e != nil {
		return Page{}, e
	}
	if d.Issues == nil {
		return Page{}, errors.New("缺少工单列表字段")
	}
	p, e := d.page(off, len(d.Issues))
	if e != nil {
		return Page{}, e
	}
	for _, x := range d.Issues {
		p.Rows = append(p.Rows, summary(x))
	}
	return p, nil
}

// Wiki indexes contain metadata only. Fetch the body on selection.
func (c *Client) wikiIndex(ctx context.Context, project int) (Page, error) {
	var d struct {
		Pages []Wiki `json:"wiki_pages"`
	}
	if e := c.get(ctx, fmt.Sprintf("projects/%d/wiki/index.json", project), nil, &d); e != nil {
		return Page{}, e
	}
	if d.Pages == nil {
		return Page{}, errors.New("缺少 Wiki 目录字段")
	}
	p := Page{Next: len(d.Pages), Total: len(d.Pages)}
	for _, w := range d.Pages {
		if w.Title != "" {
			p.Rows = append(p.Rows, Row{Title: w.Title, Kind: "Wiki", Wiki: w.Title, Project: strconv.Itoa(project), Updated: w.Updated})
		}
	}
	return p, nil
}
