package ui

import (
	"context"
	"testing"
	"time"

	r "reddesk/internal/redmine"
)

type stub struct{}

func (stub) Issue(_ context.Context, id int) (r.Issue, error) { return r.Issue{ID: id}, nil }

func (stub) Wiki(context.Context, r.Row) (r.Wiki, error) { return r.Wiki{}, r.Status(403) }

func (stub) Search(_ context.Context, q r.Query, offset int) (r.Page, error) {
	if q.Text == "expired" {
		return r.Page{}, r.Status(401)
	}
	if offset == 0 {
		return r.Page{Rows: []r.Row{{ID: 1, Title: q.Text}}, Next: 1, Total: 3, More: true}, nil
	}
	return r.Page{Rows: []r.Row{{ID: 1}, {ID: 2}}, Next: 3, Total: 3}, nil
}

func setup(t *testing.T) (*model, func() func()) {
	posts := make(chan func(), 8)
	m := &model{ctx: t.Context(), post: func(f func()) bool { posts <- f; return true }, client: stub{}}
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
	m.run(false)
	old := take()
	m.query.Text = "next"
	m.run(false)
	take()()
	old()
	if len(m.rows) != 1 || m.rows[0].Title != "next" {
		t.Fatal("stale search")
	}
	m.run(true)
	take()()
	if len(m.rows) != 2 || m.more || m.offset != 3 {
		t.Fatal("duplicate page entry")
	}
	m.selectRow(m.rows[0])
	old = take()
	m.selectRow(m.rows[1])
	take()()
	old()
	if m.issue.ID != 2 {
		t.Fatal("stale detail")
	}
	m.selectRow(m.rows[0])
	old = take()
	m.disconnect("")
	old()
	if m.issue.ID != 0 || m.client != nil || len(m.rows) != 0 {
		t.Fatal("data after logout")
	}
}

func TestSessionExpiry(t *testing.T) {
	m, take := setup(t)
	m.query.Text = "expired"
	m.run(false)
	take()()
	if m.client != nil || m.err == "" {
		t.Fatal("expired session retained")
	}
}

func TestLocalFilter(t *testing.T) {
	m, _ := setup(t)
	m.rows = []r.Row{{ID: 8042, Title: "重连后恢复任务", Project: "Core"}, {ID: 21, Title: "other"}}
	for _, term := range []string{"#8042", "恢复", "core"} {
		m.local = term
		if got := m.filteredRows(); len(got) != 1 || got[0].ID != 8042 {
			t.Fatal(term, got)
		}
	}
	m.rows = append(m.rows, r.Row{ID: 10, Project: "Core"})
	if len(m.filteredRows()) != 2 {
		t.Fatal("forgot next page")
	}
}
