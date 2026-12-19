package store

import (
	"os"
	"slices"
	"testing"
)

func TestWorkspaceIsolationAndDefaults(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, err := WorkspaceFile("https://a.invalid/path", 1)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := WorkspaceFile("https://a.invalid/path", 2)
	if a == b {
		t.Fatal("workspace file collision")
	}
	items, err := a.Load()
	if err != nil || !slices.Equal(items, DefaultWidgets()) {
		t.Fatalf("default widgets = %+v, err=%v", items, err)
	}
	custom := []Widget{
		{ID: "builtin:week_time", Kind: WidgetWeekTime, Title: "本周工时"},
		{ID: "preset:Today", Kind: WidgetPreset, Title: "预设：Today", Preset: "Today", Limit: 8},
	}
	if err := a.Save(custom); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(string(a))
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatalf("permissions = %v, err=%v", st, err)
	}
	got, err := a.Load()
	want := NormalizeWidgets(custom)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("loaded = %+v, want %+v, err=%v", got, want, err)
	}
	other, err := b.Load()
	if err != nil || !slices.Equal(other, DefaultWidgets()) {
		t.Fatalf("other user = %+v, err=%v", other, err)
	}
}

func TestWorkspaceGridOverlapAndNormalize(t *testing.T) {
	items := DefaultWidgets()
	if WidgetsOverlap(items[0], items[1]) {
		t.Fatalf("default widgets overlap: %+v", items)
	}
	// 与默认 assigned (0,0,6,4) 重叠应拒绝
	if CanPlaceWidget(items, Widget{ID: "new", Col: 2, Row: 1, ColSpan: 4, RowSpan: 2}, "") {
		t.Fatal("expected overlap rejection")
	}
	// 越界应拒绝
	if CanPlaceWidget(items, Widget{ID: "oob", Col: 9, Row: 0, ColSpan: 6, RowSpan: 2}, "") {
		t.Fatal("expected out-of-bounds rejection")
	}
	// 查找空位应落在右侧工时下方 (6, 2)
	col, row := FindFreeSlot(items, 6, 2)
	if col != 6 || row != 2 {
		t.Fatalf("FindFreeSlot = (%d, %d), want (6, 2)", col, row)
	}
	// 归一化重叠配置后任两项不可重叠
	overlap := []Widget{
		{ID: "w1", Kind: WidgetAssigned, Col: 0, Row: 0, ColSpan: 6, RowSpan: 3},
		{ID: "w2", Kind: WidgetAuthored, Col: 2, Row: 1, ColSpan: 6, RowSpan: 3},
	}
	norm := NormalizeWidgets(overlap)
	if WidgetsOverlap(norm[0], norm[1]) {
		t.Fatalf("normalized widgets still overlap: %+v", norm)
	}
}
