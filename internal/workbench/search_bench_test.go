package workbench

import (
	"fmt"
	"testing"

	r "reddesk/internal/redmine"
)

func BenchmarkLocalFilter(b *testing.B) {
	for _, n := range []int{500, 5000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			s := SearchBucket{Rows: make([]r.Row, n)}
			for i := range s.Rows {
				s.Rows[i] = r.Row{ID: i + 1, Title: "Test 中文标题任务性能检查", Project: "Demo", Kind: "Bug", State: "Open"}
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s.FilteredRows([]string{"te", "tes"}[i%2])
			}
		})
	}
}

func BenchmarkColdLocalFilter(b *testing.B) {
	rows := make([]r.Row, 5000)
	for i := range rows {
		rows[i] = r.Row{ID: i + 1, Title: "Test 中文标题任务性能检查", Project: "Demo", Kind: "Bug", State: "Open"}
	}
	b.ResetTimer()
	for range b.N {
		s := SearchBucket{Rows: rows}
		if len(s.FilteredRows("te")) != len(rows) {
			b.Fatal("missing match")
		}
	}
}
