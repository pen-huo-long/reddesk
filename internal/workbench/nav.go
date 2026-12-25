package workbench

import (
	"math"

	r "reddesk/internal/redmine"
)

const maxNavHistory = 64

type NavEntry struct {
	Key           string
	Kind          TabKind
	Row           r.Row
	SubTab        string
	ScrollY       float32
	ListSpec      *r.IssueListSpec
	ListSourceURL string
}

func (m *Model) RecordNav(from NavEntry) {
	if from.Key == "" {
		return
	}
	if n := len(m.NavBack); n > 0 {
		top := m.NavBack[n-1]
		if top.Key == from.Key && top.SubTab == from.SubTab && math.Abs(float64(top.ScrollY-from.ScrollY)) < 2 {
			m.NavBack[n-1].ScrollY = from.ScrollY
			return
		}
	}
	m.NavBack = append(m.NavBack, from)
	if len(m.NavBack) > maxNavHistory {
		m.NavBack = append([]NavEntry(nil), m.NavBack[len(m.NavBack)-maxNavHistory:]...)
	}
	m.NavForward = nil
}

func (m *Model) CanGoBack() bool {
	return len(m.NavBack) > 0
}

func (m *Model) CanGoForward() bool {
	return len(m.NavForward) > 0
}

func (m *Model) pushNav(stack []NavEntry, entry NavEntry) []NavEntry {
	if entry.Key == "" {
		return stack
	}
	if n := len(stack); n > 0 && stack[n-1].Key == entry.Key && stack[n-1].SubTab == entry.SubTab && math.Abs(float64(stack[n-1].ScrollY-entry.ScrollY)) < 2 {
		stack[n-1].ScrollY = entry.ScrollY
		return stack
	}
	stack = append(stack, entry)
	if len(stack) > maxNavHistory {
		stack = append([]NavEntry(nil), stack[len(stack)-maxNavHistory:]...)
	}
	return stack
}

func (m *Model) activateNavTarget(target NavEntry) {
	switch target.Key {
	case SearchKey:
		m.OpenSearch()
	case DashboardKey:
		m.OpenDashboard()
	default:
		if m.findTab(target.Key) != nil {
			m.ActivateTab(target.Key)
			return
		}
		if target.Kind == TabIssueList && target.ListSpec != nil {
			m.OpenIssueList(*target.ListSpec, target.ListSourceURL, false)
			return
		}
		if target.Row.ID > 0 || target.Row.Wiki != "" {
			m.OpenRow(target.Row, false)
		}
	}
}

func (m *Model) GoBack(current NavEntry) (NavEntry, bool) {
	if len(m.NavBack) == 0 {
		return NavEntry{}, false
	}
	target := m.NavBack[len(m.NavBack)-1]
	m.NavBack = m.NavBack[:len(m.NavBack)-1]
	m.NavForward = m.pushNav(m.NavForward, current)
	m.activateNavTarget(target)
	return target, true
}

func (m *Model) GoForward(current NavEntry) (NavEntry, bool) {
	if len(m.NavForward) == 0 {
		return NavEntry{}, false
	}
	target := m.NavForward[len(m.NavForward)-1]
	m.NavForward = m.NavForward[:len(m.NavForward)-1]
	m.NavBack = m.pushNav(m.NavBack, current)
	m.activateNavTarget(target)
	return target, true
}
