package redmine

import (
	"slices"
	"strings"
	"testing"
)

func TestParseIssueListLink(t *testing.T) {
	c, err := New("https://example.org/redmine", "test-key")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("multi issue_id filter with duplicate status_id", func(t *testing.T) {
		raw := "https://example.org/redmine/issues?set_filter=1&sort=id%3Adesc&status_id=%2A&f%5B%5D=status_id&op%5Bstatus_id%5D=%2A&f%5B%5D=issue_id&op%5Bissue_id%5D=%3D&v%5Bissue_id%5D%5B%5D=1001%2C1002"
		spec, ok := c.ParseIssueListLink(raw)
		if !ok {
			t.Fatal("expected link to be parsed")
		}
		if spec.ProjectSlug != "" || spec.Sort != "id:desc" || spec.HasWebCols {
			t.Fatalf("unexpected spec header: %+v", spec)
		}
		if len(spec.Filters) != 2 {
			t.Fatalf("expected 2 filters, got %+v", spec.Filters)
		}
		if spec.Filters[0].Field != "status_id" || spec.Filters[0].Op != "*" || !spec.Filters[0].Enabled {
			t.Fatalf("unexpected filter[0]: %+v", spec.Filters[0])
		}
		if spec.Filters[1].Field != "issue_id" || spec.Filters[1].Op != "=" || !slices.Equal(spec.Filters[1].Values, []string{"1001,1002"}) {
			t.Fatalf("unexpected filter[1]: %+v", spec.Filters[1])
		}
		if len(spec.ExtraParams) != 0 {
			t.Fatalf("expected no extra params, got %+v", spec.ExtraParams)
		}

		// APIParams 往返验证
		apiParams := spec.APIParams(0, 50)
		if apiParams.Get("set_filter") != "1" || apiParams.Get("sort") != "id:desc" {
			t.Fatalf("unexpected APIParams: %v", apiParams)
		}
		if !slices.Equal(apiParams["f[]"], []string{"status_id", "issue_id"}) {
			t.Fatalf("unexpected f[]: %v", apiParams["f[]"])
		}
		if apiParams.Get("op[status_id]") != "*" || apiParams.Get("op[issue_id]") != "=" || apiParams.Get("v[issue_id][]") != "1001,1002" {
			t.Fatalf("unexpected op/v: %v", apiParams)
		}

		// WebURL 往返一致
		web := spec.WebURL(c.Base())
		reparsed, ok := c.ParseIssueListLink(web)
		if !ok || !spec.Equal(reparsed) {
			t.Fatalf("roundtrip mismatch: %q -> %+v vs %+v", web, reparsed, spec)
		}
	})

	t.Run("project list with custom field, query_id and web cols", func(t *testing.T) {
		raw := "https://example.org/redmine/projects/demo/issues?set_filter=1&query_id=9&f%5B%5D=cf_12&op%5Bcf_12%5D=%7E&v%5Bcf_12%5D%5B%5D=release&c%5B%5D=subject&group_by=status&page=2&utf8=%E2%9C%93"
		spec, ok := c.ParseIssueListLink(raw)
		if !ok {
			t.Fatal("expected project list link to be parsed")
		}
		if spec.ProjectSlug != "demo" || spec.QueryID != 9 || !spec.HasWebCols {
			t.Fatalf("unexpected spec: %+v", spec)
		}
		if spec.APIPath() != "projects/demo/issues.json" {
			t.Fatalf("unexpected APIPath: %s", spec.APIPath())
		}
		if len(spec.Filters) != 1 || spec.Filters[0].Field != "cf_12" || spec.Filters[0].Op != "~" || !slices.Equal(spec.Filters[0].Values, []string{"release"}) {
			t.Fatalf("unexpected filters: %+v", spec.Filters)
		}
		if len(spec.ExtraParams) != 0 {
			t.Fatalf("expected noise params stripped, got %+v", spec.ExtraParams)
		}
	})

	t.Run("shorthand and duplicated reverse proxy prefix", func(t *testing.T) {
		raw := "http://EXAMPLE.ORG/redmine/redmine/issues?status_id=open&updated_on=%3E%3D2026-01-01"
		spec, ok := c.ParseIssueListLink(raw)
		if !ok {
			t.Fatal("expected duplicated prefix link to be parsed")
		}
		if len(spec.Filters) != 2 {
			t.Fatalf("expected 2 filters, got %+v", spec.Filters)
		}
		if spec.Filters[0].Field != "status_id" || spec.Filters[0].Op != "o" {
			t.Fatalf("unexpected status filter: %+v", spec.Filters[0])
		}
		if spec.Filters[1].Field != "updated_on" || spec.Filters[1].Op != ">=" || !slices.Equal(spec.Filters[1].Values, []string{"2026-01-01"}) {
			t.Fatalf("unexpected updated_on filter: %+v", spec.Filters[1])
		}
	})

	t.Run("bare list defaults to open status", func(t *testing.T) {
		spec, ok := c.ParseIssueListLink("https://example.org/redmine/issues")
		if !ok {
			t.Fatal("expected bare /issues to parse")
		}
		if !spec.Equal(DefaultIssueListSpec("")) {
			t.Fatalf("expected default open spec, got %+v", spec)
		}
	})

	t.Run("rejected links", func(t *testing.T) {
		rejected := []string{
			"https://example.org/redmine/issues?format=csv",
			"https://example.org/redmine/issues?format=pdf",
			"https://example.org/redmine/issues/new",
			"https://example.org/redmine/issues/1234",
			"https://example.org/redmine/issues/gantt",
			"https://example.org/redmine/projects/demo/issues/calendar",
			"https://other.example.org/redmine/issues",
			"https://user:pass@example.org/redmine/issues",
		}
		for _, raw := range rejected {
			if spec, ok := c.ParseIssueListLink(raw); ok {
				t.Fatalf("expected %q rejected, got %+v", raw, spec)
			}
		}
	})
}

func TestParseIssueListMetaHTML(t *testing.T) {
	sample := `<!doctype html><html><head><script>
var operatorLabels = {"=":"is","!":"is not","~":"contains"};
var operatorByType = {"list":["=","!"],"list_status":["o","=","!","c","*"],"string":["~","=","!~","!","^","$"]};
var availableFilters = {"status_id":{"type":"list_status","name":"状态"},"tracker_id":{"type":"list","name":"跟踪","values":[["Bug","1"],["Feature","2"]]},"assigned_to_id":{"type":"list_optional","name":"指派给","values":[["<< me >>","me"],["张三","1","活跃"]]},"watcher_id":{"type":"list","name":"跟踪者","remote":true},"cf_10":{"type":"string","name":"分支名称"}};
</script></head><body>
<select id="add_filter_select">
  <option value="">&nbsp;</option>
  <option value="tracker_id">跟踪</option>
  <option value="assigned_to_id">指派给</option>
  <optgroup label="自定义字段">
    <option value="cf_10">分支名称</option>
  </optgroup>
</select>
</body></html>`

	meta := parseIssueListMetaHTML(sample)
	if !meta.FromHTML {
		t.Fatal("expected FromHTML=true")
	}
	if len(meta.Filters) != 5 {
		t.Fatalf("expected 5 filters, got %d: %+v", len(meta.Filters), meta.Filters)
	}
	if meta.Filters["cf_10"].GroupName != "自定义字段" || meta.Filters["cf_10"].Type != "string" {
		t.Fatalf("unexpected cf_10: %+v", meta.Filters["cf_10"])
	}
	if !meta.Filters["watcher_id"].Remote {
		t.Fatal("expected watcher_id to be remote")
	}
	if len(meta.Filters["assigned_to_id"].Values) != 2 || meta.Filters["assigned_to_id"].Values[1].Group != "活跃" {
		t.Fatalf("unexpected assigned_to_id values: %+v", meta.Filters["assigned_to_id"].Values)
	}
	if !slices.Equal(meta.FilterOrder[:4], []string{"status_id", "tracker_id", "assigned_to_id", "cf_10"}) {
		t.Fatalf("unexpected filter order: %v", meta.FilterOrder)
	}
	if meta.OperatorLabels["="] != "is" || !slices.Contains(meta.OperatorByType["string"], "~") {
		t.Fatalf("unexpected operators: labels=%v byType=%v", meta.OperatorLabels, meta.OperatorByType)
	}
	if strings.TrimSpace(meta.OperatorLabel("o")) == "" {
		t.Fatal("expected fallback chinese label for o")
	}
}
