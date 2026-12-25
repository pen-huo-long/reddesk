package redmine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func server(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != "GET" || req.Header.Get("X-Redmine-API-Key") != "test-key" || strings.Contains(req.RequestURI, "test-key") || !strings.HasPrefix(req.URL.Path, "/prefix/") {
			t.Error("unexpected request")
			w.WriteHeader(400)
			return
		}
		h(w, req)
	}))
	t.Cleanup(s.Close)
	c, err := New(s.URL+"/prefix/", "test-key")
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = s.Client().Transport
	return c
}

func TestValidate(t *testing.T) {
	for _, base := range []string{"http://demo.invalid", "https://u:p@example.org", "https://example.org/?key=value", "https://example.org/#frag", "https:///path"} {
		if _, err := New(base, "x"); err == nil {
			t.Fatal(base)
		}
	}
}

func TestAuthentication(t *testing.T) {
	for _, code := range []int{302, 401, 403, 404, 429} {
		c := server(t, func(w http.ResponseWriter, req *http.Request) {
			if req.URL.Path != "/prefix/users/current.json" {
				t.Error("followed redirect")
			}
			w.Header().Set("Location", "/prefix/bad")
			w.WriteHeader(code)
		})
		if _, err := c.Me(t.Context()); !errors.Is(err, Status(code)) {
			t.Errorf("status %d: %v", code, err)
		}
	}
	c := server(t, func(w http.ResponseWriter, req *http.Request) { fmt.Fprint(w, "<html>login</html>") })
	if _, err := c.Me(t.Context()); err == nil {
		t.Fatal("accepted sign in page")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Me(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSearchAndDetails(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		switch req.URL.Path {
		case "/prefix/projects/3/search.json":
			if q.Get("q") != "备份 测试" || q.Get("titles_only") != "1" || q.Get("issues") != "1" {
				t.Error(q)
			}
			fmt.Fprint(w, `{"offset":0,"total_count":10,"results":[{"url":"/prefix/prefix/issues/42","type":"_doc"},{"url":"/prefix/issues/43"}]}`)
		case "/prefix/issues.json":
			if q.Get("issue_id") == "10,20" {
				fmt.Fprint(w, `{"issues":[{"id":10,"subject":"父任务标题","status":{"id":1,"name":"处理中"}},{"id":20,"subject":"相关任务标题","status":{"id":2,"name":"新建"}}],"offset":0,"total_count":2}`)
				return
			}
			for k, v := range map[string]string{"issue_id": "42,43", "assigned_to_id": "me", "status_id": "open", "tracker_id": "4", "priority_id": "8", "project_id": "3"} {
				if q.Get(k) != v {
					t.Errorf("wrong %s", k)
				}
			}
			fmt.Fprint(w, `{"issues":[{"id":43,"subject":"标题"}],"offset":0,"total_count":1}`)
		case "/prefix/issues/43.json":
			fmt.Fprint(w, `{"issue":{"id":43,"parent":{"id":10},"relations":[{"issue_id":43,"issue_to_id":20,"relation_type":"relates"}],"journals":[{"notes":"说明","details":[{"old_value":"1","new_value":"2"}]}],"custom_fields":[{"value":["A","B"]}],"spent_hours":0}}`)
		case "/prefix/issues/43/checklists.json":
			w.WriteHeader(404)
		default:
			t.Error(req.URL.Path)
			w.WriteHeader(404)
		}
	})
	p, e := c.Search(t.Context(), Query{Projects: []int{3}, Text: "备份 测试", Titles: true, Mine: true, Trackers: []int{4}, Statuses: []int{-1}, Priorities: []int{8}}, 0)
	if e != nil || len(p.Rows) != 1 || p.Rows[0].ID != 43 || p.Next != 2 || !p.More {
		t.Fatal(p, e)
	}
	d, e := c.Issue(t.Context(), 43)
	if e != nil || d.Estimate != nil || d.Spent == nil || d.Journals[0].Notes != "说明" || len(d.Fields) != 1 {
		t.Fatal(d, e)
	}
	if d.Parent.Subject != "父任务标题" || d.ParentStatus != "处理中" || len(d.Relations) != 1 || d.Relations[0].Subject != "相关任务标题" || d.Relations[0].Status != "新建" {
		t.Fatalf("related titles not filled: parent=%+v relations=%+v", d.Parent, d.Relations)
	}
	for _, term := range []string{"43", "#43", c.Base() + "/issues/43#note-1"} {
		p, e = c.Search(t.Context(), Query{Text: term}, 0)
		if e != nil || p.Rows[0].ID != 43 {
			t.Fatal(term, e)
		}
	}
	p, e = c.Search(t.Context(), Query{Text: c.Base() + "/issues/43#Setup-2"}, 0)
	if e != nil || len(p.Rows) != 1 || p.Rows[0].Anchor != "Setup-2" {
		t.Fatal(p, e)
	}
	if u := c.WebURL(Row{ID: 43}); u != c.Base()+"/issues/43" {
		t.Fatalf("WebURL issue = %q", u)
	}
	if u := c.WebURL(Row{Project: "a", Wiki: "手册"}); u != c.Base()+"/projects/a/wiki/%E6%89%8B%E5%86%8C" {
		t.Fatalf("WebURL wiki = %q", u)
	}
}

func TestMultiFilterAndLegacyQuery(t *testing.T) {
	q := Query{
		Projects:   []int{1, 2},
		Statuses:   []int{1, 3},
		Trackers:   []int{2, 4},
		Priorities: []int{5},
		Assignees:  []int{7},
		Mine:       true,
		Authored:   true,
		Watched:    true,
		Updated:    "7d",
		Sort:       "id:desc",
	}
	v := q.params(0)
	if v.Get("set_filter") != "1" || v.Get("sort") != "id:desc" {
		t.Fatalf("unexpected params: %v", v)
	}
	if got := strings.Join(v["v[status_id][]"], ","); got != "1,3" {
		t.Fatalf("status_id values = %q", got)
	}
	if got := strings.Join(v["v[assigned_to_id][]"], ","); got != "me,7" {
		t.Fatalf("assigned_to_id values = %q", got)
	}
	if v.Get("op[updated_on]") != ">=" || v.Get("v[watcher_id][]") != "me" {
		t.Fatalf("unexpected extra params: %v", v)
	}

	var legacy Query
	if err := json.Unmarshal([]byte(`{"Text":"abc","Project":3,"Status":-1,"Tracker":2,"Priority":4,"Mine":true}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if len(legacy.Projects) != 1 || legacy.Projects[0] != 3 || len(legacy.Statuses) != 1 || legacy.Statuses[0] != -1 ||
		len(legacy.Trackers) != 1 || legacy.Trackers[0] != 2 || len(legacy.Priorities) != 1 || legacy.Priorities[0] != 4 || !legacy.Mine {
		t.Fatalf("legacy query migration failed: %+v", legacy)
	}
}

func TestProjectOptionsAndRelatedFallback(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/prefix/issues/99.json":
			fmt.Fprint(w, `{"issue":{"id":99,"parent":{"id":10},"relations":[{"issue_id":99,"issue_to_id":20,"relation_type":"blocks"}]}}`)
		case "/prefix/issues.json":
			w.WriteHeader(403)
		case "/prefix/projects/1/versions.json":
			fmt.Fprint(w, `{"versions":[{"id":5,"name":"v1.0"}]}`)
		case "/prefix/projects/1/issue_categories.json":
			w.WriteHeader(403)
		case "/prefix/projects/1/memberships.json":
			fmt.Fprint(w, `{"memberships":[{"user":{"id":1,"name":"林舟"}},{"user":{"id":1,"name":"林舟"}}]}`)
		default:
			w.WriteHeader(404)
		}
	})
	d, err := c.Issue(t.Context(), 99)
	if err != nil || d.ID != 99 {
		t.Fatalf("issue should degrade gracefully on related error: %+v %v", d, err)
	}
	cat := c.ProjectOptions(t.Context(), 1)
	if len(cat.Versions) != 1 || cat.Versions[0].Name != "v1.0" || len(cat.Categories) != 0 || len(cat.Members) != 1 || cat.Members[0].Name != "林舟" {
		t.Fatalf("unexpected project catalog: %+v", cat)
	}
}

func TestTimeEntries(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		switch req.URL.Path {
		case "/prefix/time_entries.json":
			if q.Get("user_id") != "me" || q.Get("from") != "2026-12-14" || q.Get("to") != "2026-12-20" {
				t.Errorf("unexpected time_entries query: %v", q)
			}
			if q.Get("offset") == "0" {
				fmt.Fprint(w, `{"time_entries":[{"id":1,"project":{"id":1,"name":"示例项目"},"issue":{"id":8042},"activity":{"id":9,"name":"开发"},"hours":3.5,"comments":"修复重连","spent_on":"2026-12-15"}],"total_count":2}`)
				return
			}
			fmt.Fprint(w, `{"time_entries":[{"id":2,"project":{"id":1,"name":"示例项目"},"activity":{"id":10,"name":"会议"},"hours":1.5,"comments":"评审","spent_on":"2026-12-16"}],"total_count":2}`)
		case "/prefix/issues.json":
			if q.Get("issue_id") != "8042" {
				t.Errorf("unexpected issue_id: %q", q.Get("issue_id"))
			}
			fmt.Fprint(w, `{"issues":[{"id":8042,"subject":"网络重连后进度未更新"}]}`)
		default:
			w.WriteHeader(404)
		}
	})
	entries, err := c.TimeEntries(t.Context(), "2026-12-14", "2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Subject != "网络重连后进度未更新" || entries[0].Hours != 3.5 || entries[1].IssueID != 0 {
		t.Fatalf("unexpected time entries: %+v", entries)
	}

	denied := server(t, func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(403)
	})
	if _, err := denied.TimeEntries(t.Context(), "2026-12-14", "2026-12-20"); !errors.Is(err, Status(403)) {
		t.Fatalf("want 403 error, got %v", err)
	}
}

func TestWiki(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/prefix/search.json":
			fmt.Fprint(w, `{"total_count":1,"results":[{"type":"_doc","url":"/prefix/prefix/projects/a/wiki/备份"}]}`)
		case "/prefix/projects/a/wiki/备份.json":
			fmt.Fprint(w, `{"wiki_page":{"title":"备份","text":"正文"}}`)
		default:
			t.Error(req.URL.Path)
		}
	})
	p, e := c.Search(t.Context(), Query{Text: "备份", Wiki: true}, 0)
	if e != nil || len(p.Rows) != 1 {
		t.Fatal(p, e)
	}
	w, e := c.Wiki(t.Context(), p.Rows[0])
	if e != nil || w.Text != "正文" {
		t.Fatal(w, e)
	}
	if _, e = c.Search(t.Context(), Query{Text: "https://external.invalid/prefix/issues/43"}, 0); e == nil {
		t.Fatal("accepted external link")
	}
}

func TestPaginationGuard(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		fmt.Fprint(w, `{"total_count":10,"offset":0,"issues":[]}`)
	})
	for _, offset := range []int{0, 5} {
		if _, e := c.Search(t.Context(), Query{}, offset); e == nil {
			t.Fatal("no progress")
		}
	}
}

func TestDirectory(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/prefix/projects/12/wiki/index.json" {
			t.Error(req.URL.Path)
		}
		fmt.Fprint(w, `{"wiki_pages":[{"title":"示例","version":1}]}`)
	})
	p, e := c.Search(t.Context(), Query{Projects: []int{12}, Wiki: true}, 0)
	if e != nil || len(p.Rows) != 1 || p.Rows[0].Key() != "12/示例" {
		t.Fatal(e, p)
	}
}

func TestMedia(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/prefix/attachments/download/7":
			fmt.Fprint(w, "bytes")
		case "/prefix/attachments/download/8":
			http.Redirect(w, req, "/prefix/attachments/download/7", 302)
		default:
			t.Errorf("unexpected request %s", req.URL.Path)
		}
	})
	a := Attachment{ID: 7, Filename: "screenshot.PNG"}
	if b, e := c.Media(t.Context(), a); e != nil || string(b) != "bytes" {
		t.Fatal(e)
	}
	a.ID = 8
	if _, e := c.Media(t.Context(), a); !errors.Is(e, Status(302)) {
		t.Fatal(e)
	}
	a.Filesize = 17 << 20
	if _, e := c.Media(t.Context(), a); e == nil {
		t.Fatal("oversized image accepted")
	}
}

func TestParseLinkNoteAnchorAndChecklists(t *testing.T) {
	c, err := New("https://example.org/redmine", "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	row, ok := c.ParseLink("http://example.org/redmine/issues/12345#note-19")
	if !ok || row.ID != 12345 || row.Note != 19 {
		t.Fatalf("expected #note-19 parsed, got row=%+v ok=%v", row, ok)
	}

	sc := server(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/prefix/issues/77.json":
			fmt.Fprint(w, `{"issue":{"id":77,"subject":"清单测试"}}`)
		case "/prefix/issues/77/checklists.json":
			fmt.Fprint(w, `{"checklists":[{"id":2,"subject":"第二项","is_done":true,"position":2},{"id":1,"subject":"第一项","is_done":false,"position":1}]}`)
		default:
			w.WriteHeader(404)
		}
	})
	iss, err := sc.Issue(t.Context(), 77)
	if err != nil {
		t.Fatal(err)
	}
	if len(iss.Checklists) != 2 || iss.Checklists[0].Subject != "第一项" || iss.Checklists[1].Subject != "第二项" || !iss.Checklists[1].Done {
		t.Fatalf("expected sorted checklists from fallback endpoint, got %+v", iss.Checklists)
	}
}

func TestVersionsFilterSortAndHTMLMeta(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/prefix/projects/1.json":
			fmt.Fprint(w, `{"project":{"id":1,"name":"Demo"}}`)
		case "/prefix/projects/1/versions.json":
			fmt.Fprint(w, `{"versions":[
				{"id":9,"name":"v1-closed","status":"closed","due_date":"2025-01-01"},
				{"id":8,"name":"v2-locked","status":"locked","due_date":"2026-01-01"},
				{"id":4,"name":"z-tbd","status":"open"},
				{"id":3,"name":"a-tbd","status":"open"},
				{"id":2,"name":"v2-late","status":"open","due_date":"2027-06-01"},
				{"id":1,"name":"v2-early","status":"open","due_date":"2027-01-01"}
			]}`)
		case "/prefix/issues/42":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<html><body>
				<form id="issue-form">
				<p><label for="issue_project_id">项目 <span class="required">*</span></label><select id="issue_project_id"><option value="1" selected>Demo</option></select></p>
				<p><label for="issue_tracker_id">跟踪 <span class="required">*</span></label><select id="issue_tracker_id"><option value="1" selected>Bug</option><option value="2">Task</option></select></p>
				<p><label for="issue_status_id">状态 <span class="required">*</span></label><select id="issue_status_id"><option value="1" selected>New</option><option value="2">In Progress</option></select></p>
				<p><label for="issue_fixed_version_id">目标版本 <span class="required">*</span></label><select id="issue_fixed_version_id"><option value=""></option></select></p>
				<p><label for="issue_custom_field_values_11">测试任务类型 <span class="required">*</span></label>
				<select id="issue_custom_field_values_11" class="list_cf required">
					<option value="">&nbsp;</option>
					<option value="功能测试">功能测试</option>
					<option value="性能测试">性能测试</option>
				</select></p>
				<p><label for="issue_custom_field_values_14">兼容性测试</label>
				<select id="issue_custom_field_values_14" class="bool_cf">
					<option value="">&nbsp;</option>
					<option value="1">是</option>
					<option value="0">否</option>
				</select></p>
				<p><label>指派给(多人)</label>
				<input type="checkbox" name="issue[custom_field_values][13][]" value="1">
				<input type="checkbox" name="issue[custom_field_values][13][]" value="2"></p>
				</form>
				<a class="user" href="/prefix/users/5">@alice</a>
				<a class="user" href="/prefix/users/6">TEAM-A 张明</a>
			</body></html>`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	pc := c.ProjectOptions(t.Context(), 1)
	if len(pc.AllVersions) != 6 {
		t.Fatalf("expected 6 all versions, got %d", len(pc.AllVersions))
	}
	wantOpen := []int{1, 2, 3, 4}
	if len(pc.Versions) != len(wantOpen) {
		t.Fatalf("expected %d open versions, got %+v", len(wantOpen), pc.Versions)
	}
	for i, wid := range wantOpen {
		if pc.Versions[i].ID != wid {
			t.Fatalf("open versions order mismatch at %d: got %+v", i, pc.Versions)
		}
	}

	meta, err := c.FetchIssuePageMeta(t.Context(), 42)
	if err != nil {
		t.Fatalf("FetchIssuePageMeta: %v", err)
	}
	if cf11 := meta.CustomFields[11]; cf11.Format != "list" || !cf11.Required || len(cf11.Options) != 3 {
		t.Fatalf("unexpected cf11 meta: %+v", cf11)
	}
	if cf14 := meta.CustomFields[14]; cf14.Format != "bool" || len(cf14.Options) != 3 || cf14.Options[1].Label != "是" {
		t.Fatalf("unexpected cf14 meta: %+v", cf14)
	}
	if cf13 := meta.CustomFields[13]; !cf13.Multiple || cf13.Format != "user" {
		t.Fatalf("unexpected cf13 meta: %+v", cf13)
	}
	if meta.Users[6] != "TEAM-A 张明" || len(meta.MentionUserIDs) != 1 || meta.MentionUserIDs[0] != 5 {
		t.Fatalf("unexpected user meta: %+v", meta)
	}
	if meta.TrackerID != 1 || meta.StatusID != 1 || len(meta.AllowedStatuses) != 2 || meta.AllowedStatuses[1].Name != "In Progress" {
		t.Fatalf("unexpected status/tracker meta: %+v", meta)
	}
	if !meta.RequiredCore["fixed_version_id"] || !meta.CoreFields["fixed_version_id"] {
		t.Fatalf("expected required fixed_version_id core field: core=%+v req=%+v", meta.CoreFields, meta.RequiredCore)
	}
	if len(meta.CustomFieldOrder) != 3 || meta.CustomFieldOrder[0] != 11 || meta.CustomFieldOrder[2] != 13 {
		t.Fatalf("unexpected custom field order: %+v", meta.CustomFieldOrder)
	}
}

func TestSearchRelevanceSorting(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/prefix/search.json":
			// 服务端默认按时间返回：#200 更新更晚但仅正文命中，#100 更早但标题精确命中
			fmt.Fprint(w, `{"offset":0,"total_count":2,"results":[
				{"url":"/prefix/issues/200","title":"普通任务","description":"某处提到 备份恢复 关键词"},
				{"url":"/prefix/issues/100","title":"备份恢复","description":"详细说明"}
			]}`)
		case "/prefix/issues.json":
			fmt.Fprint(w, `{"offset":0,"total_count":2,"issues":[
				{"id":200,"subject":"普通任务","updated_on":"2026-12-20T00:00:00Z","priority":{"id":2,"name":"高"}},
				{"id":100,"subject":"备份恢复","updated_on":"2026-12-01T00:00:00Z","priority":{"id":1,"name":"普通"}}
			]}`)
		default:
			w.WriteHeader(404)
		}
	})
	p, err := c.Search(t.Context(), Query{Text: "备份恢复"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) != 2 || p.Rows[0].ID != 100 || p.Rows[1].ID != 200 {
		t.Fatalf("expected relevance order [100, 200], got %+v", p.Rows)
	}
	pTime, err := c.Search(t.Context(), Query{Text: "备份恢复", Sort: "updated_on:desc,id:desc"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pTime.Rows) != 2 || pTime.Rows[0].ID != 200 || pTime.Rows[1].ID != 100 {
		t.Fatalf("expected explicit time order [200, 100], got %+v", pTime.Rows)
	}
}

func TestWikiAncestorsAndCycleGuard(t *testing.T) {
	// 1. 正常 3 级上级回溯
	c := server(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/prefix/projects/demo/wiki/Leaf.json":
			fmt.Fprint(w, `{"wiki_page":{"title":"Leaf","text":"body","version":1,"parent":{"title":"Mid"}}}`)
		case "/prefix/projects/demo/wiki/index.json":
			fmt.Fprint(w, `{"wiki_pages":[{"title":"Root"},{"title":"Mid","parent":{"title":"Root"}},{"title":"Leaf","parent":{"title":"Mid"}}]}`)
		default:
			w.WriteHeader(404)
		}
	})
	w, err := c.Wiki(t.Context(), Row{Project: "demo", Wiki: "Leaf"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.Ancestors, []string{"Root", "Mid"}) {
		t.Fatalf("expected ancestors [Root Mid], got %+v", w.Ancestors)
	}

	// 2. index.json 失败时优雅降级为单级父页面
	c2 := server(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/prefix/projects/demo/wiki/Leaf.json":
			fmt.Fprint(w, `{"wiki_page":{"title":"Leaf","text":"body","version":1,"parent":{"title":"Mid"}}}`)
		default:
			w.WriteHeader(500)
		}
	})
	w2, err := c2.Wiki(t.Context(), Row{Project: "demo", Wiki: "Leaf"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w2.Ancestors, []string{"Mid"}) {
		t.Fatalf("expected fallback ancestor [Mid], got %+v", w2.Ancestors)
	}

	// 3. 防环路保护
	loop := buildWikiAncestors("A", "B", map[string]string{"B": "C", "C": "B"})
	if !slices.Equal(loop, []string{"C", "B"}) {
		t.Fatalf("expected loop-safe ancestors [C B], got %+v", loop)
	}
}
