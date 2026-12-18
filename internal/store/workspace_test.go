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
	if err != nil || !slices.Equal(got, custom) {
		t.Fatalf("loaded = %+v, want %+v, err=%v", got, custom, err)
	}
	other, err := b.Load()
	if err != nil || !slices.Equal(other, DefaultWidgets()) {
		t.Fatalf("other user = %+v, err=%v", other, err)
	}
}
