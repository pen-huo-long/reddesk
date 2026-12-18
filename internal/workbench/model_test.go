package workbench

import (
	"context"
	"testing"
	"time"

	r "reddesk/internal/redmine"
)

type stub struct{}

func (stub) Issue(_ context.Context, id int) (r.Issue, error) { return r.Issue{ID: id}, nil }

func (stub) Wiki(context.Context, r.Row) (r.Wiki, error) { return r.Wiki{}, r.Status(403) }

func (stub) ProjectOptions(context.Context, int) r.ProjectCatalog { return r.ProjectCatalog{} }

func (stub) Search(_ context.Context, q r.Query, offset int) (r.Page, error) {
	if q.Text == "expired" {
		return r.Page{}, r.Status(401)
	}
	if offset == 0 {
		return r.Page{Rows: []r.Row{{ID: 1, Title: q.Text}}, Next: 1, Total: 3, More: true}, nil
	}
	return r.Page{Rows: []r.Row{{ID: 1}, {ID: 2}}, Next: 3, Total: 3}, nil
}

func setup(t *testing.T) (*Model, func() func()) {
	posts := make(chan func(), 8)
	m := &Model{ctx: t.Context(), post: func(f func()) bool { posts <- f; return true }, client: stub{}}
	return m, func() func() {
		select {
		case f := <-posts:
			return f
		case <-time.After(2 * time.Second):
			t.Fatal("no update")
			return nil
		}
	}
}

func TestLateResults(t *testing.T) {
	m, take := setup(t)
	m.Run(false)
	old := take()
	m.Query.Text = "next"
	m.Run(false)
	take()()
	old()
	if len(m.Rows) != 1 || m.Rows[0].Title != "next" {
		t.Fatal("stale search")
	}
	m.Run(true)
	take()()
	if len(m.Rows) != 2 || m.More || m.Offset != 3 {
		t.Fatal("duplicate page entry")
	}
	m.SelectRow(m.Rows[0])
	old = take()
	m.SelectRow(m.Rows[1])
	take()()
	old()
	if m.Issue.ID != 2 {
		t.Fatal("stale detail")
	}
	m.SelectRow(m.Rows[0])
	old = take()
	m.Disconnect("")
	old()
	if m.Issue.ID != 0 || m.client != nil || len(m.Rows) != 0 {
		t.Fatal("data after logout")
	}
}

func TestSessionExpiry(t *testing.T) {
	m, take := setup(t)
	m.Query.Text = "expired"
	m.Run(false)
	take()()
	if m.client != nil || m.Err == "" {
		t.Fatal("expired session retained")
	}
}

func TestLocalFilter(t *testing.T) {
	m, _ := setup(t)
	m.Rows = []r.Row{{ID: 8042, Title: "重连后恢复任务", Project: "Core"}, {ID: 21, Title: "other"}}
	for _, term := range []string{"#8042", "恢复", "core"} {
		m.Local = term
		if got := m.FilteredRows(); len(got) != 1 || got[0].ID != 8042 {
			t.Fatal(term, got)
		}
	}
	m.Rows = append(m.Rows, r.Row{ID: 10, Project: "Core"})
	if len(m.FilteredRows()) != 2 {
		t.Fatal("forgot next page")
	}
}
