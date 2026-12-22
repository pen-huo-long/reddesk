package ui

import (
	"testing"

	r "reddesk/internal/redmine"
)

func TestVisibleFilterStatusesTrimsLastSix(t *testing.T) {
	short := []r.Ref{
		{ID: 1, Name: "新建"},
		{ID: 2, Name: "处理中"},
		{ID: 3, Name: "已解决"},
	}
	if got := visibleFilterStatuses(short); len(got) != 3 {
		t.Fatalf("expected all 3 statuses kept when <= 6, got %d", len(got))
	}
	six := make([]r.Ref, 6)
	for i := range six {
		six[i] = r.Ref{ID: i + 1, Name: "S"}
	}
	if got := visibleFilterStatuses(six); len(got) != 6 {
		t.Fatalf("expected all 6 statuses kept when == 6, got %d", len(got))
	}
	ten := make([]r.Ref, 10)
	for i := range ten {
		ten[i] = r.Ref{ID: i + 1, Name: "S"}
	}
	got := visibleFilterStatuses(ten)
	if len(got) != 4 || got[0].ID != 1 || got[3].ID != 4 {
		t.Fatalf("expected first 4 statuses kept when 10 total, got %+v", got)
	}
}
