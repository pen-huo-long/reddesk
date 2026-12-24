//go:build dev && mock && vivahead

package ui

import (
	"fmt"
	"testing"

	"github.com/vivaui/viva/headless"
	v "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"reddesk/tools/mockserver"
)

func TestLongHistoryJump(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := mockserver.Start()
	defer srv.Close()
	m, app, page := buildConfig(t.Context(), "", "", srv.Client)
	w, err := headless.Open(desktop.Configure(v.NewPage(page), app), nil, headless.Options{ReferenceText: true})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(w.Expect("text", "#8042", "within", "3000"))
	check(w.ClickLabel("#8042 网络重连后进度未更新"))
	check(w.Expect("text", "检查列表", "within", "3000"))
	tab := m.ActiveTab()
	x := &tab.Issue
	j := x.Journals[0]
	x.Journals = nil
	for i := 1; i <= 1000; i++ {
		j.ID = i
		j.Notes = fmt.Sprintf("LongJournal%d", i)
		x.Journals = append(x.Journals, j)
	}
	tab.PendingNote = 901
	for range 8 {
		check(w.Frame())
	}
	state := m.viewState(tab.Key)
	if len(state.historyRows) != 1000 || len(state.read.docs) > 100 {
		t.Fatalf("rows=%d docs=%d", len(state.historyRows), len(state.read.docs))
	}
	if state.activeScrollOffset < 50000 {
		t.Fatalf("jump offset=%f", state.activeScrollOffset)
	}
	check(w.Expect("text", "LongJournal901", "within", "1500"))
	for _, n := range []int{15, 222, 430, 610, 805, 999} {
		tab.PendingNote = n
		for range 8 {
			check(w.Frame())
		}
		check(w.Expect("text", fmt.Sprintf("LongJournal%d", n), "within", "1500"))
	}
	if len(state.read.docs) > 100 || len(state.read.parsed) > 100 {
		t.Fatalf("retained offscreen history: docs=%d parsed=%d", len(state.read.docs), len(state.read.parsed))
	}
}
