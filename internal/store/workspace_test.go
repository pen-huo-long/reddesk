package store

import (
	"os"
	"reflect"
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
	if err != nil || !reflect.DeepEqual(items, DefaultWidgets()) {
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
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded = %+v, want %+v, err=%v", got, want, err)
	}
	other, err := b.Load()
	if err != nil || !reflect.DeepEqual(other, DefaultWidgets()) {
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

func TestResolveWidgetResize(t *testing.T) {
	// 1. 右侧有空位：扩大左侧模块将右侧模块向右推动（保持原宽度）
	withSpace := []Widget{
		{ID: "left", Kind: WidgetAssigned, Col: 0, Row: 0, ColSpan: 4, RowSpan: 3},
		{ID: "right", Kind: WidgetWeekTime, Col: 4, Row: 0, ColSpan: 4, RowSpan: 2},
	}
	got, ok := ResolveWidgetResize(withSpace, "left", 6, 3)
	if !ok || got[0].ColSpan != 6 || got[1].Col != 6 || got[1].ColSpan != 4 {
		t.Fatalf("expected right widget pushed to col 6 keeping span 4: ok=%v got=%+v", ok, got)
	}

	// 2. 右侧触底：扩大左侧模块自动压缩右侧模块；拖回原宽完全复原；再拖窄右侧跟着拉宽
	touchEdge := DefaultWidgets() // left: (0,0,6,4), right: (6,0,6,2)
	got, ok = ResolveWidgetResize(touchEdge, "builtin:assigned", 8, 4)
	if !ok || got[0].ColSpan != 8 || got[1].Col != 8 || got[1].ColSpan != 4 {
		t.Fatalf("expected right widget shrunk to (8,4): ok=%v got=%+v", ok, got)
	}
	restored, ok := ResolveWidgetResize(touchEdge, "builtin:assigned", 6, 4)
	if !ok || restored[1].Col != 6 || restored[1].ColSpan != 6 {
		t.Fatalf("expected right widget restored to (6,6): ok=%v got=%+v", ok, restored)
	}
	wider, ok := ResolveWidgetResize(touchEdge, "builtin:assigned", 4, 4)
	if !ok || wider[0].ColSpan != 4 || wider[1].Col != 4 || wider[1].ColSpan != 8 {
		t.Fatalf("expected right widget expanded to (4,8): ok=%v got=%+v", ok, wider)
	}

	// 3. 挤压到低于 MinWidgetCols 时拒绝
	if _, ok := ResolveWidgetResize(touchEdge, "builtin:assigned", 10, 4); ok {
		t.Fatal("expected resize rejected when neighbor would shrink below MinWidgetCols")
	}

	// 4. 向下扩大推挤下方模块，拖回后还原
	vertical := []Widget{
		{ID: "top", Kind: WidgetAssigned, Col: 0, Row: 0, ColSpan: 6, RowSpan: 2},
		{ID: "bottom", Kind: WidgetAuthored, Col: 0, Row: 2, ColSpan: 6, RowSpan: 2},
	}
	down, ok := ResolveWidgetResize(vertical, "top", 6, 4)
	if !ok || down[1].Row != 4 {
		t.Fatalf("expected bottom widget pushed down to row 4: ok=%v got=%+v", ok, down)
	}
	up, ok := ResolveWidgetResize(vertical, "top", 6, 2)
	if !ok || up[1].Row != 2 {
		t.Fatalf("expected bottom widget restored to row 2: ok=%v got=%+v", ok, up)
	}
}
