package workbench

import (
	"strings"
	"testing"

	r "reddesk/internal/redmine"
)

func TestSearchIndexNormalization(t *testing.T) {
	row := r.Row{ID: 123, Title: "Test 中文 İΣẞ", Owner: "Český", State: "OPEN", Priority: "Высокий", Project: "🚀", Kind: "Bug"}
	if got, want := searchText(row), strings.ToLower("Test 中文 İΣẞ Český OPEN Высокий 🚀 Bug #123"); got != want {
		t.Fatalf("%q != %q", got, want)
	}
}

func TestSearchPageIndex(t *testing.T) {
	a, b := r.Row{ID: 1, Title: "Alpha"}, r.Row{ID: 2, Title: "Beta"}
	bucket := SearchBucket{Rows: []r.Row{a}}
	add := func(rows ...r.Row) {
		index := make([]string, len(rows))
		for i, row := range rows {
			index[i] = searchText(row)
		}
		bucket.appendPage(rows, index)
	}
	add(a, b, b)
	if got := bucket.FilteredRows("beta"); len(got) != 1 || got[0].ID != 2 || len(bucket.Rows) != 2 {
		t.Fatal("restored page mismatch")
	}
	add(r.Row{ID: 3, Title: "BETAtest"}, a)
	if len(bucket.FilteredRows("beta")) != 2 {
		t.Fatal("stale filter after append")
	}
	bucket.reset()
	add(a, a)
	if len(bucket.FilteredRows("#1")) != 1 {
		t.Fatal("stale key after reset")
	}
}
