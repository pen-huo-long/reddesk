package redmine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Query struct {
	Text       string
	Projects   []int
	Statuses   []int // -1 表示未关闭，-2 表示已关闭，>0 表示具体状态 ID
	Trackers   []int
	Priorities []int
	Assignees  []int
	Authors    []int
	Versions   []int
	Categories []int
	Updated    string // "", "1d", "7d", "30d", "90d"
	Sort       string // "", "created_on:desc,id:desc", "priority:desc,updated_on:desc", "due_date:asc,id:desc", "id:desc"
	Mine       bool   // 指派给我
	Authored   bool   // 我创建的
	Watched    bool   // 我关注的
	Wiki       bool
	Titles     bool
	Limit      int `json:"-"` // 运行期单页条数覆盖（工作台分页用），不持久化
}

// TodoQuery 返回默认的“我的待办”查询条件。
func TodoQuery() Query {
	return Query{Mine: true, Statuses: []int{-1}}
}

// Clone 深拷贝 Query 及其切片字段。
func (q Query) Clone() Query {
	q.Projects = slices.Clone(q.Projects)
	q.Statuses = slices.Clone(q.Statuses)
	q.Trackers = slices.Clone(q.Trackers)
	q.Priorities = slices.Clone(q.Priorities)
	q.Assignees = slices.Clone(q.Assignees)
	q.Authors = slices.Clone(q.Authors)
	q.Versions = slices.Clone(q.Versions)
	q.Categories = slices.Clone(q.Categories)
	return q
}

// Equal 比较两个 Query 的全部字段是否一致。
func (q Query) Equal(other Query) bool {
	return q.Text == other.Text &&
		q.Updated == other.Updated &&
		q.Sort == other.Sort &&
		q.Mine == other.Mine &&
		q.Authored == other.Authored &&
		q.Watched == other.Watched &&
		q.Wiki == other.Wiki &&
		q.Titles == other.Titles &&
		slices.Equal(q.Projects, other.Projects) &&
		slices.Equal(q.Statuses, other.Statuses) &&
		slices.Equal(q.Trackers, other.Trackers) &&
		slices.Equal(q.Priorities, other.Priorities) &&
		slices.Equal(q.Assignees, other.Assignees) &&
		slices.Equal(q.Authors, other.Authors) &&
		slices.Equal(q.Versions, other.Versions) &&
		slices.Equal(q.Categories, other.Categories)
}

// HasFilters 判断除 Text 和 Wiki 外是否设置了任意筛选、排序或搜索范围条件。
func (q Query) HasFilters() bool {
	return len(q.Projects) > 0 ||
		len(q.Statuses) > 0 ||
		len(q.Trackers) > 0 ||
		len(q.Priorities) > 0 ||
		len(q.Assignees) > 0 ||
		len(q.Authors) > 0 ||
		len(q.Versions) > 0 ||
		len(q.Categories) > 0 ||
		q.Updated != "" ||
		q.Sort != "" ||
		q.Mine ||
		q.Authored ||
		q.Watched ||
		q.Titles
}

// IsDefaultTodo 判断是否处于未加任何关键词与筛选的默认待办状态。
func (q Query) IsDefaultTodo() bool {
	return !q.Wiki && strings.TrimSpace(q.Text) == "" && !q.HasFilters()
}

// UnmarshalJSON 兼容旧版预设文件中的单值筛选字段。
func (q *Query) UnmarshalJSON(data []byte) error {
	type alias Query
	var aux struct {
		alias
		Project  int `json:"Project"`
		Status   int `json:"Status"`
		Tracker  int `json:"Tracker"`
		Priority int `json:"Priority"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*q = Query(aux.alias)
	if len(q.Projects) == 0 && aux.Project != 0 {
		q.Projects = []int{aux.Project}
	}
	if len(q.Statuses) == 0 && aux.Status != 0 {
		q.Statuses = []int{aux.Status}
	}
	if len(q.Trackers) == 0 && aux.Tracker != 0 {
		q.Trackers = []int{aux.Tracker}
	}
	if len(q.Priorities) == 0 && aux.Priority != 0 {
		q.Priorities = []int{aux.Priority}
	}
	return nil
}

type Row struct {
	ID                                                          int
	Note                                                        int `json:"-"`
	Title, Project, Kind, State, Priority, Owner, Updated, Wiki string
	Progress                                                    int
}

func (r Row) Key() string {
	if r.Wiki != "" {
		return r.Project + "/" + r.Wiki
	}
	return strconv.Itoa(r.ID)
}

func summary(x Issue) Row {
	return Row{
		ID:       x.ID,
		Title:    x.Subject,
		Project:  x.Project.Name,
		Kind:     x.Tracker.Name,
		State:    x.Status.Name,
		Priority: x.Priority.Name,
		Owner:    x.Assignee.Name,
		Updated:  x.Updated,
		Progress: x.Progress,
	}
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

func (c *Client) ParseLink(raw string) (Row, bool) {
	return c.parseLink(raw)
}

func parseNoteFragment(fragment string) int {
	f := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(fragment)), "#")
	if !strings.HasPrefix(f, "note-") {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimPrefix(f, "note-"))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func (c *Client) parseLink(raw string) (Row, bool) {
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Host != "" && !strings.EqualFold(u.Host, c.base.Host) {
		return Row{}, false
	}
	if u.Scheme != "" && u.Scheme != "https" && !(u.Scheme == "http" && strings.EqualFold(u.Host, c.base.Host)) {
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
		return Row{ID: id, Note: parseNoteFragment(u.Fragment)}, e == nil && id > 0
	}
	if len(parts) == 4 && parts[0] == "projects" && parts[2] == "wiki" && parts[3] != "" {
		return Row{Title: parts[3], Kind: "Wiki", Project: parts[1], Wiki: parts[3]}, true
	}
	return Row{}, false
}

func sinceDate(updated string, now time.Time) string {
	days := 0
	switch updated {
	case "1d":
		days = 1
	case "7d":
		days = 7
	case "30d":
		days = 30
	case "90d":
		days = 90
	default:
		return ""
	}
	return now.AddDate(0, 0, -days).Format("2006-01-02")
}

func (q Query) useMultiFilter() bool {
	return len(q.Projects) > 1 ||
		len(q.Statuses) > 1 ||
		len(q.Trackers) > 1 ||
		len(q.Priorities) > 1 ||
		len(q.Assignees) > 1 ||
		len(q.Authors) > 1 ||
		len(q.Versions) > 1 ||
		len(q.Categories) > 1 ||
		(q.Mine && len(q.Assignees) > 0) ||
		(q.Authored && len(q.Authors) > 0)
}

func addFilterValues(v url.Values, field, op string, vals ...string) {
	v.Add("f[]", field)
	v.Set("op["+field+"]", op)
	for _, val := range vals {
		v.Add("v["+field+"][]", val)
	}
}

func intStrings(ids []int, positiveOnly bool) []string {
	var out []string
	for _, id := range ids {
		if positiveOnly && id <= 0 {
			continue
		}
		if !positiveOnly && id == 0 {
			continue
		}
		out = append(out, strconv.Itoa(id))
	}
	return out
}

func (q Query) params(offset int) url.Values {
	sort := "updated_on:desc,id:desc"
	if q.Sort != "" {
		sort = q.Sort
	}
	limit := 50
	if q.Limit > 0 {
		limit = q.Limit
	}
	v := url.Values{
		"offset": {strconv.Itoa(offset)},
		"limit":  {strconv.Itoa(limit)},
		"sort":   {sort},
	}
	since := sinceDate(q.Updated, time.Now())

	if !q.useMultiFilter() {
		v.Set("status_id", "*")
		if len(q.Statuses) == 1 {
			switch q.Statuses[0] {
			case -1:
				v.Set("status_id", "open")
			case -2:
				v.Set("status_id", "closed")
			default:
				if q.Statuses[0] > 0 {
					v.Set("status_id", strconv.Itoa(q.Statuses[0]))
				}
			}
		}
		for k, ids := range map[string][]int{
			"project_id":       q.Projects,
			"tracker_id":       q.Trackers,
			"priority_id":      q.Priorities,
			"fixed_version_id": q.Versions,
			"category_id":      q.Categories,
		} {
			if len(ids) == 1 && ids[0] > 0 {
				v.Set(k, strconv.Itoa(ids[0]))
			}
		}
		if q.Mine {
			v.Set("assigned_to_id", "me")
		} else if len(q.Assignees) == 1 && q.Assignees[0] > 0 {
			v.Set("assigned_to_id", strconv.Itoa(q.Assignees[0]))
		}
		if q.Authored {
			v.Set("author_id", "me")
		} else if len(q.Authors) == 1 && q.Authors[0] > 0 {
			v.Set("author_id", strconv.Itoa(q.Authors[0]))
		}
		if q.Watched {
			v.Set("watcher_id", "me")
		}
		if since != "" {
			v.Set("updated_on", ">="+since)
		}
		return v
	}

	v.Set("set_filter", "1")
	if len(q.Statuses) == 0 {
		addFilterValues(v, "status_id", "*")
	} else if len(q.Statuses) == 1 && q.Statuses[0] == -1 {
		addFilterValues(v, "status_id", "o")
	} else if len(q.Statuses) == 1 && q.Statuses[0] == -2 {
		addFilterValues(v, "status_id", "c")
	} else if vals := intStrings(q.Statuses, true); len(vals) > 0 {
		addFilterValues(v, "status_id", "=", vals...)
	} else {
		addFilterValues(v, "status_id", "*")
	}

	for _, pair := range []struct {
		field string
		ids   []int
	}{
		{"project_id", q.Projects},
		{"tracker_id", q.Trackers},
		{"priority_id", q.Priorities},
		{"fixed_version_id", q.Versions},
		{"category_id", q.Categories},
	} {
		if vals := intStrings(pair.ids, true); len(vals) > 0 {
			addFilterValues(v, pair.field, "=", vals...)
		}
	}

	var assignees []string
	if q.Mine {
		assignees = append(assignees, "me")
	}
	assignees = append(assignees, intStrings(q.Assignees, true)...)
	if len(assignees) > 0 {
		addFilterValues(v, "assigned_to_id", "=", assignees...)
	}

	var authors []string
	if q.Authored {
		authors = append(authors, "me")
	}
	authors = append(authors, intStrings(q.Authors, true)...)
	if len(authors) > 0 {
		addFilterValues(v, "author_id", "=", authors...)
	}

	if q.Watched {
		addFilterValues(v, "watcher_id", "=", "me")
	}
	if since != "" {
		addFilterValues(v, "updated_on", ">=", since)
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
			if len(q.Projects) != 1 || q.Projects[0] <= 0 {
				return Page{}, errors.New("请输入 Wiki 关键词，或在筛选中选择单个项目浏览目录")
			}
			return c.wikiIndex(ctx, q.Projects[0])
		}
		return c.issues(ctx, q.params(offset), offset)
	}
	path := "search.json"
	if len(q.Projects) == 1 && q.Projects[0] > 0 {
		path = fmt.Sprintf("projects/%d/search.json", q.Projects[0])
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
