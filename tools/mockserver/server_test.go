//go:build dev && mock

package mockserver

import (
	"testing"

	"reddesk/internal/redmine"
)

func TestMockSearch(t *testing.T) {
	s := Start()
	defer s.Close()
	ctx := t.Context()
	search := func(q redmine.Query) []redmine.Row {
		t.Helper()
		p, err := s.Client.Search(ctx, q, 0)
		if err != nil {
			t.Fatal(err)
		}
		return p.Rows
	}
	if rows := search(redmine.Query{Text: "重连", Statuses: []int{-2}}); len(rows) != 1 || rows[0].ID != 7994 {
		t.Fatalf("closed issues: %+v", rows)
	}
	q := redmine.Query{Text: "网络", Projects: []int{1}, Wiki: true}
	rows := search(q)
	if len(rows) != 1 {
		t.Fatalf("wiki results: %+v", rows)
	}
	if _, err := s.Client.Wiki(ctx, rows[0]); err != nil {
		t.Fatal(err)
	}
	q.Titles = true
	if rows := search(q); len(rows) != 0 {
		t.Fatalf("titles only: %+v", rows)
	}
}
