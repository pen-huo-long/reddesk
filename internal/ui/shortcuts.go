package ui

import (
	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/workbench"
)

type shortcutAction uint8

const (
	ActionNavBack shortcutAction = iota + 1
	ActionNavForward
)

type shortcutChord struct {
	mods gfx.Modifiers
	key  string
}

// 默认快捷键映射表，后续支持自定义快捷键时可在此覆盖。
var defaultShortcuts = map[shortcutAction][]shortcutChord{
	ActionNavBack: {
		{0, "mouse_back"},
		{v.Alt, "left"},
	},
	ActionNavForward: {
		{0, "mouse_forward"},
		{v.Alt, "right"},
	},
}

func shortcutTriggered(action shortcutAction) bool {
	for _, ch := range defaultShortcuts[action] {
		if v.Shortcut(ch.mods, ch.key) {
			return true
		}
	}
	return false
}

func (m *model) currentNavEntry() workbench.NavEntry {
	if m.IsSearchActive() {
		cat := m.searchCat
		if cat != "wiki" {
			cat = "issues"
		}
		return workbench.NavEntry{
			Key:     workbench.SearchKey,
			Kind:    workbench.TabSearch,
			SubTab:  cat,
			ScrollY: m.searchScrollY[cat],
		}
	}
	t := m.ActiveTab()
	if t == nil {
		return workbench.NavEntry{}
	}
	st := m.viewState(t.Key)
	scrollKey := "统一"
	switch t.Kind {
	case workbench.TabWiki:
		scrollKey = "Wiki"
	case workbench.TabDashboard:
		scrollKey = "dashboard"
	case workbench.TabIssueList:
		spec := t.ListSpec.Clone()
		return workbench.NavEntry{
			Key:           t.Key,
			Kind:          t.Kind,
			SubTab:        "list",
			ScrollY:       st.listScrollY["list"],
			ListSpec:      &spec,
			ListSourceURL: t.ListSourceURL,
		}
	}
	return workbench.NavEntry{
		Key:     t.Key,
		Kind:    t.Kind,
		Row:     t.Row,
		SubTab:  scrollKey,
		ScrollY: st.scrollOffset[scrollKey],
	}
}

func (m *model) navigateToIssueList(spec r.IssueListSpec, sourceURL string, afterActive bool) {
	cur := m.currentNavEntry()
	if cur.Key != "" {
		m.RecordNav(cur)
	}
	m.OpenIssueList(spec, sourceURL, afterActive)
}

func (m *model) navigateToRow(row r.Row, afterActive bool) {
	if row.ID <= 0 && row.Wiki == "" {
		return
	}
	targetKey := workbench.TabKeyForRow(row)
	cur := m.currentNavEntry()
	if cur.Key != "" && (cur.Key != targetKey || row.Note > 0 || row.Anchor != "") {
		m.RecordNav(cur)
	}
	m.OpenRow(row, afterActive)
}

func (m *model) navigateToTab(key string) {
	if key == "" {
		return
	}
	cur := m.currentNavEntry()
	if cur.Key != "" && cur.Key != key {
		m.RecordNav(cur)
	}
	m.ActivateTab(key)
}

func (m *model) navigateToSearch() {
	cur := m.currentNavEntry()
	if cur.Key != "" && cur.Key != workbench.SearchKey {
		m.RecordNav(cur)
	}
	m.focusSearch = true
	m.OpenSearch()
}

func (m *model) applyNavRestore(target workbench.NavEntry) {
	if target.Key == workbench.SearchKey {
		cat := target.SubTab
		if cat != "wiki" {
			cat = "issues"
		}
		m.searchCat = cat
		if m.pendingSearchY == nil {
			m.pendingSearchY = make(map[string]float32)
		}
		m.pendingSearchY[cat] = target.ScrollY
		return
	}
	if target.Key == workbench.DashboardKey || target.Key == "" {
		return
	}
	st := m.viewState(target.Key)
	if target.Kind == workbench.TabIssueList {
		if st.listPendingY == nil {
			st.listPendingY = make(map[string]float32)
		}
		st.listPendingY["list"] = target.ScrollY
		return
	}
	st.jumpToNote = 0
	st.jumpToComments = 0
	st.scrollToBottom = 0
	if target.Kind == workbench.TabIssue {
		st.pendingSubTab = "统一"
	} else {
		st.pendingSubTab = "Wiki"
	}
	st.pendingScroll = target.ScrollY
	st.hasPending = true
}

func (m *model) navigateBack() {
	target, ok := m.GoBack(m.currentNavEntry())
	if !ok {
		return
	}
	m.applyNavRestore(target)
}

func (m *model) navigateForward() {
	target, ok := m.GoForward(m.currentNavEntry())
	if !ok {
		return
	}
	m.applyNavRestore(target)
}

func bindScrollOffset(area v.Box, offsets map[string]float32, pending map[string]float32, key string, loaded bool) {
	st := area.ScrollState()
	if st == nil {
		return
	}
	if target, ok := pending[key]; ok {
		if target <= 0 {
			st.ScrollTo(0)
			delete(pending, key)
			offsets[key] = 0
			return
		}
		if st.Content > st.Viewport {
			clamped := min(target, st.Max())
			st.ScrollTo(clamped)
			delete(pending, key)
			offsets[key] = clamped
			return
		}
		if loaded && st.Content > 0 && st.Content <= st.Viewport {
			delete(pending, key)
			offsets[key] = 0
		}
		return
	}
	if !loaded || st.Content <= 0 {
		return
	}
	offsets[key] = st.Offset
}
