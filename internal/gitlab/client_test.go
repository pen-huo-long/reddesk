package gitlab

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExtractBranchesSkipsCodeAndURLs(t *testing.T) {
	src := `
普通描述提到 feature/demo-8042 以及 demo-web:hotfix/fix-12，重复的 feature/demo-8042 应去重。
<pre><code>feature/in-html-code</code></pre>
<code>hotfix/in-code-tag</code>
` + "```" + `
feature/in-fence
` + "```" + `
行内 ` + "`feature/in-backtick`" + ` 和 @hotfix/in-textile@ 都应跳过。
URL https://gitlab.example.org/group/repo/-/tree/feature/in-url 也应跳过。
最后还有一个 demo-core:feature/last-one。
`
	got := ExtractBranches(src, []string{"hotfix", "feature"})
	want := []string{"feature/demo-8042", "demo-web:hotfix/fix-12", "demo-core:feature/last-one"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("ExtractBranches got %v, want %v", got, want)
	}
}

func TestExtractBranchesFromField(t *testing.T) {
	got := ExtractBranchesFromField("feature/a-1, demo-web:hotfix/b-2\nmain\nfeature/", []string{"hotfix", "feature"})
	want := []string{"feature/a-1", "demo-web:hotfix/b-2"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("ExtractBranchesFromField got %v, want %v", got, want)
	}
}

func TestMatchIssueInBranch(t *testing.T) {
	if MatchIssueInBranch("feature/8042", 804) {
		t.Fatal("804 should not match feature/8042")
	}
	if !MatchIssueInBranch("feature/804", 804) {
		t.Fatal("804 should match feature/804")
	}
	if !MatchIssueInBranch("hotfix/fix-804-v2", 804) {
		t.Fatal("804 should match hotfix/fix-804-v2")
	}
}

func TestFormatHelpers(t *testing.T) {
	if got := FormatMergeDuration("2026-12-01T00:00:00Z", "2026-12-03T02:15:00Z"); got != "2天2小时15分钟" {
		t.Fatalf("unexpected duration: %q", got)
	}
	if got := FormatMergeDuration("2026-12-01T00:00:00Z", "2026-12-01T00:00:20Z"); got != "0分钟" {
		t.Fatalf("unexpected short duration: %q", got)
	}
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	if got := FormatRelativeTime("2026-12-20T11:00:00Z", now); got != "2 天前" {
		t.Fatalf("unexpected relative time: %q", got)
	}
	assignee := &UserRef{Name: "林舟"}
	mrs := []MergeRequest{
		{State: "opened", Assignee: assignee, Draft: false, BlockingDiscussionsResolved: true, Author: UserRef{Name: "周宁"}, WebURL: "https://gitlab.example.org/mr/1"},
		{State: "opened", Assignee: assignee, Draft: true, BlockingDiscussionsResolved: true, Author: UserRef{Name: "周宁"}, WebURL: "https://gitlab.example.org/mr/2"},
		{State: "opened", BlockingDiscussionsResolved: false, Author: UserRef{Name: "周宁"}, WebURL: "https://gitlab.example.org/mr/3"},
	}
	expMerge := FormatMergeableExport(mrs)
	if expMerge != "林舟:\nhttps://gitlab.example.org/mr/1" {
		t.Fatalf("unexpected mergeable export: %q", expMerge)
	}
	expUnres := FormatUnresolvedExport(mrs)
	if expUnres != "周宁\nhttps://gitlab.example.org/mr/3" {
		t.Fatalf("unexpected unresolved export: %q", expUnres)
	}
}

func TestClientEndpointsAndSecurity(t *testing.T) {
	var sawTokenOnTest bool
	var searchCalls int
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gitlab/api/v4/user":
			if r.Header.Get("PRIVATE-TOKEN") != "tok-123" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "name": "Demo", "username": "demo"})
		case "/gitlab/api/v4/projects":
			searchCalls++
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"id": 123, "name": "demo-core-oem", "path": "demo-core-oem", "path_with_namespace": "team/demo-core-oem"},
				{"id": 7, "name": "demo-core", "path": "demo-core", "path_with_namespace": "team/demo-core"},
			})
		case "/gitlab/api/v4/projects/7/merge_requests":
			if r.URL.Query().Get("search") == "804" {
				_ = json.NewEncoder(w).Encode([]MergeRequest{
					{ID: 1, SourceBranch: "feature/804", State: "opened"},
					{ID: 2, SourceBranch: "feature/8042", State: "opened"},
				})
				return
			}
			_ = json.NewEncoder(w).Encode([]MergeRequest{
				{ID: 3, SourceBranch: r.URL.Query().Get("source_branch"), State: "merged"},
			})
		case "/gitlab/api/v4/projects/7/pipelines":
			_ = json.NewEncoder(w).Encode([]Pipeline{{ID: 99, Status: "success", Ref: r.URL.Query().Get("ref")}})
		case "/gitlab/api/v4/projects/7/merge_requests/101/pipelines":
			_ = json.NewEncoder(w).Encode([]Pipeline{{ID: 701, Status: "success", WebURL: "https://gitlab.example.org/p/701"}})
		case "/gitlab/api/v4/redirect":
			http.Redirect(w, r, "https://evil.example.org", http.StatusFound)
		case "/custom-tests":
			if r.Header.Get("PRIVATE-TOKEN") != "" {
				sawTokenOnTest = true
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"rows": []map[string]any{
					{
						"id":                 10,
						"status":             "success",
						"gitlab_pipeline_id": 555,
						"creation_time":      "2026-12-20T10:00:00Z",
						"user":               map[string]any{"lastname": "张", "firstname": "三"},
						"variables": []map[string]any{
							{"key": "BRANCH", "value": "feature/804"},
							{"key": "RESOURCE", "value": "pg-centos7"},
							{"key": "TESTCASE_PRIORITY", "value": "P0"},
						},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := Config{
		URL:                     srv.URL + "/gitlab",
		DefaultProject:          "demo-core",
		CustomTestURL:           srv.URL + "/custom-tests",
		CustomTestProjectFilter: "demo-core",
	}
	c, err := New(cfg, "tok-123")
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = srv.Client().Transport

	msg, err := c.TestConnection(t.Context())
	if err != nil || !strings.Contains(msg, "Demo") || !strings.Contains(msg, "team/demo-core (#7)") {
		t.Fatalf("TestConnection got (%q, %v)", msg, err)
	}
	if searchCalls != 1 {
		t.Fatalf("expected 1 project search call, got %d", searchCalls)
	}
	// Cached short name lookup must not trigger a second search request
	resolvedID, err := c.ResolveProject(t.Context(), "demo-core")
	if err != nil || resolvedID != "7" || searchCalls != 1 {
		t.Fatalf("ResolveProject got (%q, %v), searchCalls=%d", resolvedID, err, searchCalls)
	}
	mrs, err := c.IssueMergeRequests(t.Context(), 804)
	if err != nil || len(mrs) != 1 || mrs[0].ID != 1 {
		t.Fatalf("IssueMergeRequests got (%+v, %v)", mrs, err)
	}
	bmrs, err := c.BranchMergeRequests(t.Context(), ParseBranch("demo-core:feature/abc", nil))
	if err != nil || len(bmrs) != 1 || bmrs[0].SourceBranch != "feature/abc" {
		t.Fatalf("BranchMergeRequests got (%+v, %v)", bmrs, err)
	}
	pipes, err := c.BranchPipelines(t.Context(), ParseBranch("feature/abc", nil))
	if err != nil || len(pipes) != 1 || pipes[0].ID != 99 {
		t.Fatalf("BranchPipelines got (%+v, %v)", pipes, err)
	}
	latestPipe, err := c.MergeRequestLatestPipeline(t.Context(), 7, 101)
	if err != nil || latestPipe == nil || latestPipe.ID != 701 || latestPipe.Status != "success" {
		t.Fatalf("MergeRequestLatestPipeline got (%+v, %v)", latestPipe, err)
	}
	if searchCalls != 1 {
		t.Fatalf("expected cached project lookup to stay at 1 call, got %d", searchCalls)
	}
	jobs, err := c.CustomTestJobs(t.Context(), []string{"feature/804", "other:feature/999"})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("CustomTestJobs got (%+v, %v)", jobs, err)
	}
	if sawTokenOnTest {
		t.Fatal("custom test endpoint must not receive PRIVATE-TOKEN")
	}
	if got := jobs[0].FormatResources(); got != "centos7:pg" {
		t.Fatalf("unexpected resources: %q", got)
	}
	if got := jobs[0].UserDisplay(); got != "张三" {
		t.Fatalf("unexpected user display: %q", got)
	}
	if _, err := c.doGet(t.Context(), c.apiURL("/api/v4/redirect", nil), true, maxGitLabRespBytes); err == nil {
		t.Fatal("expected redirect to fail")
	}
}
