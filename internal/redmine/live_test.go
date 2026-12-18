//go:build live

package redmine

import (
	"context"
	"os"
	"testing"
)

func TestLive(t *testing.T) {
	if os.Getenv("REDDESK_LIVE") != "yes" {
		t.Skip("opt in only")
	}
	c, e := New(os.Getenv("REDMINE_BASE_URL"), os.Getenv("REDMINE_API_KEY"))
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	if _, e = c.Me(ctx); e != nil {
		t.Fatal(e)
	}
	catalog := c.Catalog(ctx)
	t.Logf("catalog: projects=%d statuses=%d trackers=%d priorities=%d partial=%v", len(catalog.Projects), len(catalog.Statuses), len(catalog.Trackers), len(catalog.Priorities), catalog.Partial)
	for i, q := range []Query{{Mine: true, Status: -1}, {Text: "backup", Titles: true}, {Wiki: true, Text: "backup", Titles: true}} {
		p, e := c.Search(ctx, q, 0)
		if e != nil || len(p.Rows) == 0 {
			t.Errorf("query %d: %v, rows=%d", i, e, len(p.Rows))
			continue
		}
		t.Logf("query %d rows=%d more=%t", i, len(p.Rows), p.More)
		if p.More && i == 0 {
			page, err := c.Search(ctx, q, p.Next)
			if err != nil || page.Next <= p.Next {
				t.Errorf("pagination: %v", err)
			}
		}
		if q.Wiki {
			w, e := c.Wiki(ctx, p.Rows[0])
			if e != nil || w.Text == "" {
				t.Errorf("wiki %v", e)
			}
		} else {
			d, e := c.Issue(ctx, p.Rows[0].ID)
			if e != nil || d.Subject == "" {
				t.Errorf("issue %v", e)
			} else {
				t.Logf("fields=%d journals=%d", len(d.Fields), len(d.Journals))
				if i == 0 {
					pages, err := c.Search(ctx, Query{Wiki: true, Project: d.Project.ID}, 0)
					if err != nil {
						t.Log(err)
					} else {
						t.Logf("wiki directory: %d", len(pages.Rows))
					}
					filtered, err := c.Search(ctx, Query{Project: d.Project.ID, Tracker: d.Tracker.ID, Priority: d.Priority.ID, Status: d.Status.ID, Mine: true}, 0)
					if err != nil || len(filtered.Rows) == 0 {
						t.Errorf("combined filters: %v", err)
					}
				}
			}
		}
	}
}
