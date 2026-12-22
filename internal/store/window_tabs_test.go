package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"reddesk/internal/datadir"
	"reddesk/internal/redmine"
)

func TestWindowStatePersistenceAndBounds(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	def := LoadWindowState()
	if def.Width != DefaultWindowWidth || def.Height != DefaultWindowHeight || def.HasOrigin || def.Maximized {
		t.Fatalf("unexpected default window state: %+v", def)
	}
	want := WindowState{Width: 1440, Height: 900, HasOrigin: true, X: 120, Y: 80, Maximized: true}
	if err := SaveWindowState(want); err != nil {
		t.Fatal(err)
	}
	got := LoadWindowState()
	if got != want {
		t.Fatalf("loaded = %+v, want %+v", got, want)
	}
	// 越界尺寸与坐标回退安全默认
	norm := NormalizeWindowState(WindowState{Width: 200, Height: 99999, HasOrigin: true, X: 99999, Y: -99999})
	if norm.Width != DefaultWindowWidth || norm.Height != DefaultWindowHeight || norm.HasOrigin {
		t.Fatalf("unexpected normalized state: %+v", norm)
	}
	// 多屏合理负坐标保留
	multi := NormalizeWindowState(WindowState{Width: 1280, Height: 800, HasOrigin: true, X: -2560, Y: -1080})
	if !multi.HasOrigin || multi.X != -2560 || multi.Y != -1080 {
		t.Fatalf("expected valid multi-monitor negative origin preserved, got %+v", multi)
	}
}

func TestUpdateTabsOneShotAndNoPlaintextBase(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	base := "https://example.invalid/redmine"
	tabs := []SavedTab{
		{Key: "dashboard", Kind: "dashboard", Title: "我的工作台", Pinned: true},
		{Key: "issue:101", Kind: "issue", Title: "#101 示例", Row: redmine.Row{ID: 101, Title: "示例"}, Pinned: true},
	}
	if err := SaveUpdateTabs(base, 7, "issue:101", tabs); err != nil {
		t.Fatal(err)
	}
	cfg, err := datadir.Config()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(cfg, "update-restore-tabs.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "example.invalid") {
		t.Fatal("saved update tabs must not contain plaintext instance URL")
	}
	// 不同账号不匹配且立即消费删除
	if _, ok := ConsumeUpdateTabs(base, 8); ok {
		t.Fatal("different user must not restore tabs")
	}
	if _, ok := ConsumeUpdateTabs(base, 7); ok {
		t.Fatal("update tabs file must be removed after first consume")
	}
	// 同账号首次读取成功，二次读取为 false
	if err := SaveUpdateTabs(base, 7, "issue:101", tabs); err != nil {
		t.Fatal(err)
	}
	got, ok := ConsumeUpdateTabs(base, 7)
	if !ok || got.ActiveKey != "issue:101" || len(got.Tabs) != 2 || !got.Tabs[1].Pinned {
		t.Fatalf("unexpected restored tabs: ok=%v got=%+v", ok, got)
	}
	if _, ok := ConsumeUpdateTabs(base, 7); ok {
		t.Fatal("second consume must return false")
	}
}
