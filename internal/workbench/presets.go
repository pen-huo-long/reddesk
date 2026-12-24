package workbench

import (
	"strconv"
	"strings"

	r "reddesk/internal/redmine"
	"reddesk/internal/store"
)

const maxSearchSnapshots = 8

type SearchSnapshot struct {
	Query        r.Query
	Applied      r.Query
	Local        string
	SearchRan    bool
	Category     string
	IssueRows    []r.Row
	IssueTotal   int
	IssueOffset  int
	IssueMore    bool
	WikiRows     []r.Row
	WikiTotal    int
	WikiOffset   int
	WikiMore     bool
	IssueScrollY float32
	WikiScrollY  float32
}

func (m *Model) Save(items []store.Preset) bool {
	if m.file == "" || m.file.Save(items) != nil {
		m.Message = "无法保存预设，请检查配置目录"
		return false
	}
	m.Presets = items
	if len(m.SearchSnapshots) > 0 {
		valid := make(map[string]bool, len(items)+1)
		valid[""] = true
		for _, p := range items {
			valid[p.Name] = true
		}
		for k := range m.SearchSnapshots {
			if !valid[k] {
				delete(m.SearchSnapshots, k)
			}
		}
		kept := m.searchSnapshotOrder[:0]
		for _, k := range m.searchSnapshotOrder {
			if valid[k] {
				kept = append(kept, k)
			}
		}
		m.searchSnapshotOrder = kept
	}
	m.Message = "预设已保存"
	return true
}

func (m *Model) SaveSearchSnapshot(category string, issueScrollY, wikiScrollY float32) {
	if m.SearchSnapshots == nil {
		m.SearchSnapshots = make(map[string]SearchSnapshot)
	}
	if category != "wiki" {
		category = "issues"
	}
	issueRows := make([]r.Row, len(m.IssueResults.Rows))
	copy(issueRows, m.IssueResults.Rows)
	wikiRows := make([]r.Row, len(m.WikiResults.Rows))
	copy(wikiRows, m.WikiResults.Rows)
	key := m.ActivePreset
	m.SearchSnapshots[key] = SearchSnapshot{
		Query:        m.Query.Clone(),
		Applied:      m.Applied.Clone(),
		Local:        m.Local,
		SearchRan:    m.SearchRan,
		Category:     category,
		IssueRows:    issueRows,
		IssueTotal:   m.IssueResults.Total,
		IssueOffset:  m.IssueResults.Offset,
		IssueMore:    m.IssueResults.More,
		WikiRows:     wikiRows,
		WikiTotal:    m.WikiResults.Total,
		WikiOffset:   m.WikiResults.Offset,
		WikiMore:     m.WikiResults.More,
		IssueScrollY: issueScrollY,
		WikiScrollY:  wikiScrollY,
	}
	found := false
	for i, k := range m.searchSnapshotOrder {
		if k == key {
			copy(m.searchSnapshotOrder[i:], m.searchSnapshotOrder[i+1:])
			m.searchSnapshotOrder[len(m.searchSnapshotOrder)-1] = key
			found = true
			break
		}
	}
	if !found {
		m.searchSnapshotOrder = append(m.searchSnapshotOrder, key)
	}
	for len(m.SearchSnapshots) > maxSearchSnapshots && len(m.searchSnapshotOrder) > 0 {
		evictKey := m.searchSnapshotOrder[0]
		if evictKey == m.ActivePreset {
			if len(m.searchSnapshotOrder) < 2 {
				break
			}
			evictKey = m.searchSnapshotOrder[1]
			m.searchSnapshotOrder = append(m.searchSnapshotOrder[:1], m.searchSnapshotOrder[2:]...)
		} else {
			m.searchSnapshotOrder = m.searchSnapshotOrder[1:]
		}
		delete(m.SearchSnapshots, evictKey)
	}
}

func (m *Model) SwitchPreset(name, category string, issueScrollY, wikiScrollY float32) (SearchSnapshot, bool) {
	var target *store.Preset
	for i := range m.Presets {
		if m.Presets[i].Name == name {
			target = &m.Presets[i]
			break
		}
	}
	if target == nil {
		return SearchSnapshot{}, false
	}
	m.SaveSearchSnapshot(category, issueScrollY, wikiScrollY)
	m.ActivePreset = target.Name
	if snap, ok := m.SearchSnapshots[target.Name]; ok && snap.SearchRan && snap.Applied.Equal(target.Query) {
		m.IssueResults.stop()
		m.WikiResults.stop()
		m.IssueResults.Busy = false
		m.WikiResults.Busy = false
		m.Query = snap.Query.Clone()
		m.Applied = snap.Applied.Clone()
		m.Local = snap.Local
		m.SearchRan = snap.SearchRan

		m.IssueResults.reset()
		m.IssueResults.Rows = append([]r.Row(nil), snap.IssueRows...)
		m.IssueResults.Total = snap.IssueTotal
		m.IssueResults.Offset = snap.IssueOffset
		m.IssueResults.More = snap.IssueMore

		m.WikiResults.reset()
		m.WikiResults.Rows = append([]r.Row(nil), snap.WikiRows...)
		m.WikiResults.Total = snap.WikiTotal
		m.WikiResults.Offset = snap.WikiOffset
		m.WikiResults.More = snap.WikiMore
		return snap, true
	}
	m.Query = target.Query.Clone()
	m.RunSearch("all", false)
	return SearchSnapshot{}, false
}

func (m *Model) MovePreset(index, delta int) bool {
	dst := index + delta
	if index < 0 || index >= len(m.Presets) || dst < 0 || dst >= len(m.Presets) || index == dst {
		return false
	}
	items := make([]store.Preset, len(m.Presets))
	copy(items, m.Presets)
	items[index], items[dst] = items[dst], items[index]
	return m.Save(items)
}

func (m *Model) DuplicatePreset(index int) (store.Preset, bool) {
	if index < 0 || index >= len(m.Presets) {
		return store.Preset{}, false
	}
	orig := m.Presets[index]
	baseName := orig.Name + " 副本"
	exists := func(name string) bool {
		for _, p := range m.Presets {
			if p.Name == name {
				return true
			}
		}
		return false
	}
	name := baseName
	for n := 2; exists(name); n++ {
		name = baseName + " " + strconv.Itoa(n)
	}
	dup := store.Preset{Name: name, Query: orig.Query.Clone()}
	items := make([]store.Preset, 0, len(m.Presets)+1)
	items = append(items, m.Presets[:index+1]...)
	items = append(items, dup)
	items = append(items, m.Presets[index+1:]...)
	if !m.Save(items) {
		return store.Preset{}, false
	}
	return dup, true
}

func (m *Model) RenamePreset(index int, newName string) bool {
	newName = strings.TrimSpace(newName)
	if index < 0 || index >= len(m.Presets) || newName == "" {
		return false
	}
	oldName := m.Presets[index].Name
	if oldName == newName {
		return true
	}
	for i, p := range m.Presets {
		if i != index && p.Name == newName {
			m.Message = "名称已存在，请换一个名称"
			return false
		}
	}
	var oldSnap SearchSnapshot
	hasOldSnap := false
	if m.SearchSnapshots != nil {
		oldSnap, hasOldSnap = m.SearchSnapshots[oldName]
	}
	items := make([]store.Preset, len(m.Presets))
	copy(items, m.Presets)
	items[index].Name = newName
	if !m.Save(items) {
		return false
	}
	if hasOldSnap {
		if m.SearchSnapshots == nil {
			m.SearchSnapshots = make(map[string]SearchSnapshot)
		}
		delete(m.SearchSnapshots, oldName)
		m.SearchSnapshots[newName] = oldSnap
		m.searchSnapshotOrder = append(m.searchSnapshotOrder, newName)
	}
	if m.ActivePreset == oldName {
		m.ActivePreset = newName
	}
	// 同步工作台里引用该预设的模块
	changedWidgets := false
	nextWidgets := make([]store.Widget, len(m.Widgets))
	copy(nextWidgets, m.Widgets)
	for i := range nextWidgets {
		if nextWidgets[i].Kind == store.WidgetPreset && nextWidgets[i].Preset == oldName {
			nextWidgets[i].Preset = newName
			if nextWidgets[i].Title == "预设："+oldName {
				nextWidgets[i].Title = "预设：" + newName
			}
			if nextWidgets[i].ID == "preset:"+oldName {
				nextWidgets[i].ID = "preset:" + newName
			}
			changedWidgets = true
		}
	}
	if changedWidgets {
		m.Widgets = nextWidgets
		if m.workspaceFile != "" {
			_ = m.workspaceFile.Save(nextWidgets)
		}
	}
	return true
}

func (m *Model) DeletePreset(index int) bool {
	if index < 0 || index >= len(m.Presets) {
		return false
	}
	oldName := m.Presets[index].Name
	items := make([]store.Preset, 0, len(m.Presets)-1)
	items = append(items, m.Presets[:index]...)
	items = append(items, m.Presets[index+1:]...)
	if !m.Save(items) {
		return false
	}
	if m.SearchSnapshots != nil {
		delete(m.SearchSnapshots, oldName)
	}
	if m.ActivePreset == oldName {
		m.ActivePreset = ""
	}
	return true
}
