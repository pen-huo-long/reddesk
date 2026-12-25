package workbench

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
)

type TabKind uint8

const (
	TabDashboard TabKind = iota
	TabSearch
	TabIssue
	TabWiki
	TabIssueList
)

type Tab struct {
	JournalEdit     *JournalEdit
	Key             string
	Kind            TabKind
	Title           string
	Pinned          bool
	Row             r.Row
	Issue           r.Issue
	Wiki            r.Wiki
	ListSpec        r.IssueListSpec
	ListDraft       r.IssueListSpec
	ListSourceURL   string
	ListBucket      SearchBucket
	ListLocal       string
	ListLoaded      bool
	Loading         bool
	Err             string
	PendingAnchor   string
	PendingNote     int
	DetailContext   context.Context
	detail          task
	cancelContent   context.CancelFunc
	GitLabBranches  []string
	GitLabBranchMRs map[string][]gitlab.MergeRequest
	GitLabPrimaryMR map[string]gitlab.MergeRequest
	GitLabAllMRs    []gitlab.MergeRequest
	GitLabTests     []gitlab.TestJob
	GitLabLoading   bool
	GitLabErr       string
	GitLabVer       int
	gitlabTask      task
	LastSyncedAt    time.Time
	LastCheckedAt   time.Time
}

func (t *Tab) Permanent() bool {
	return t != nil && t.Key == DashboardKey
}

type ClosedTab struct {
	Key           string
	Kind          TabKind
	Title         string
	Row           r.Row
	Pinned        bool
	ListSpec      *r.IssueListSpec
	ListSourceURL string
}

const (
	DashboardKey = "dashboard"
	SearchKey    = "search"
	maxClosed    = 20
)

func TabKeyForRow(row r.Row) string {
	if row.Wiki != "" {
		return "wiki:" + row.Project + "/" + row.Wiki
	}
	return fmt.Sprintf("issue:%d", row.ID)
}

func titleForRow(row r.Row) string {
	if row.Wiki != "" {
		if row.Title != "" {
			return row.Title
		}
		return row.Wiki
	}
	if row.Title != "" {
		return fmt.Sprintf("#%d %s", row.ID, row.Title)
	}
	return fmt.Sprintf("#%d", row.ID)
}

func (m *Model) findTab(key string) *Tab {
	for _, t := range m.Tabs {
		if t.Key == key {
			return t
		}
	}
	return nil
}

func (m *Model) IsSearchActive() bool {
	return m.ActiveKey == SearchKey
}

func (m *Model) ActiveTab() *Tab {
	if m.ActiveKey == SearchKey {
		return nil
	}
	if t := m.findTab(m.ActiveKey); t != nil {
		return t
	}
	if len(m.Tabs) > 0 {
		m.ActiveKey = m.Tabs[0].Key
		return m.Tabs[0]
	}
	return nil
}

func (m *Model) ActivateTab(key string) {
	if m.findTab(key) == nil {
		return
	}
	m.ActiveKey = key
	m.mru = slices.DeleteFunc(m.mru, func(k string) bool { return k == key })
	m.mru = append(m.mru, key)
	m.MaybeRefreshActive()
}

func (m *Model) insertTab(t *Tab, afterActive bool) {
	m.ClosedTabs = slices.DeleteFunc(m.ClosedTabs, func(c ClosedTab) bool { return c.Key == t.Key })
	pinnedEnd := 0
	for pinnedEnd < len(m.Tabs) && (m.Tabs[pinnedEnd].Permanent() || m.Tabs[pinnedEnd].Pinned) {
		pinnedEnd++
	}
	pos := len(m.Tabs)
	if afterActive {
		for i, cur := range m.Tabs {
			if cur.Key == m.ActiveKey {
				pos = i + 1
				break
			}
		}
	}
	if t.Permanent() {
		pos = 0
	} else if t.Pinned {
		pos = pinnedEnd
	} else if pos < pinnedEnd {
		pos = pinnedEnd
	}
	m.Tabs = slices.Insert(m.Tabs, pos, t)
	m.ActivateTab(t.Key)
}

func (m *Model) OpenDashboard() *Tab {
	if t := m.findTab(DashboardKey); t != nil {
		t.Pinned = true
		m.ActivateTab(DashboardKey)
		return t
	}
	t := &Tab{Key: DashboardKey, Kind: TabDashboard, Title: "我的工作台", Pinned: true}
	m.insertTab(t, false)
	return t
}

func (m *Model) OpenSearch() {
	m.ActiveKey = SearchKey
	m.mru = slices.DeleteFunc(m.mru, func(k string) bool { return k == SearchKey })
	m.mru = append(m.mru, SearchKey)
}

func (m *Model) CloseSearch() bool {
	if !m.IsSearchActive() {
		return false
	}
	target := ""
	for i := len(m.mru) - 1; i >= 0; i-- {
		k := m.mru[i]
		if k != SearchKey && m.findTab(k) != nil {
			target = k
			break
		}
	}
	if target == "" {
		if m.findTab(DashboardKey) != nil {
			target = DashboardKey
		} else if len(m.Tabs) > 0 {
			target = m.Tabs[0].Key
		}
	}
	if target == "" {
		return false
	}
	m.ActivateTab(target)
	return true
}

func (m *Model) MoveTab(key string, targetIndex int) bool {
	from := -1
	for i, t := range m.Tabs {
		if t.Key == key {
			from = i
			break
		}
	}
	if from < 0 || m.Tabs[from].Permanent() {
		return false
	}
	permEnd := 0
	for permEnd < len(m.Tabs) && m.Tabs[permEnd].Permanent() {
		permEnd++
	}
	pinnedEnd := permEnd
	for pinnedEnd < len(m.Tabs) && m.Tabs[pinnedEnd].Pinned {
		pinnedEnd++
	}
	low, high := pinnedEnd, len(m.Tabs)-1
	if m.Tabs[from].Pinned {
		low, high = permEnd, pinnedEnd-1
	}
	if targetIndex < low {
		targetIndex = low
	}
	if targetIndex > high {
		targetIndex = high
	}
	if targetIndex == from {
		return false
	}
	t := m.Tabs[from]
	m.Tabs = slices.Delete(m.Tabs, from, from+1)
	m.Tabs = slices.Insert(m.Tabs, targetIndex, t)
	return true
}

func (m *Model) OpenRow(row r.Row, afterActive bool) *Tab {
	if row.ID <= 0 && row.Wiki == "" {
		return nil
	}
	key := TabKeyForRow(row)
	if t := m.findTab(key); t != nil {
		if row.Note > 0 || row.Anchor != "" {
			t.PendingAnchor = row.Anchor
			t.PendingNote = row.Note
		}
		m.ActivateTab(key)
		return t
	}
	kind := TabIssue
	if row.Wiki != "" {
		kind = TabWiki
	}
	t := &Tab{
		Key:         key,
		Kind:        kind,
		Title:       titleForRow(row),
		Row:         row,
		PendingNote: row.Note, PendingAnchor: row.Anchor,
	}
	m.insertTab(t, afterActive)
	m.loadTab(t)
	return t
}

func (m *Model) ReloadTab(key string) {
	t := m.findTab(key)
	if t == nil {
		return
	}
	switch t.Kind {
	case TabDashboard:
		m.RefreshAllWidgets()
	case TabSearch:
		m.RunSearch("all", false)
	case TabIssueList:
		m.LoadIssueList(key, false)
	case TabIssue, TabWiki:
		m.loadTab(t)
	}
}

func (m *Model) loadTab(t *Tab) {
	m.loadTabMode(t, false)
}

func (t *Tab) stopContent() {
	if t.cancelContent != nil {
		t.cancelContent()
		t.cancelContent = nil
	}
	t.DetailContext = nil
}

func (t *Tab) stopTasks() {
	t.detail.stop()
	t.gitlabTask.stop()
	t.ListBucket.stop()
	t.stopContent()
}

func (m *Model) loadTabMode(t *Tab, silent bool) {
	c := m.client
	if c == nil || (t.Kind != TabIssue && t.Kind != TabWiki) {
		return
	}
	ctx, seq := t.detail.begin(m.ctx)
	if !silent {
		t.Loading = true
		t.Err = ""
	}
	post := m.post
	row := t.Row
	go func() {
		var issue r.Issue
		var wiki r.Wiki
		var err error
		if t.Kind == TabWiki {
			wiki, err = c.Wiki(ctx, row)
		} else {
			issue, err = c.Issue(ctx, row.ID)
		}
		post(func() {
			if seq != t.detail.seq || m.findTab(t.Key) != t || m.client != c {
				return
			}
			if !silent {
				t.Loading = false
			}
			if err != nil {
				t.detail.stop()
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				if silent {
					m.noteAutoRefreshFailure()
					return
				}
				t.Err = err.Error()
				return
			}
			// Transfer the successful request context to the displayed snapshot.
			// A later probe may cancel a request without tearing down this view.
			t.stopContent()
			t.DetailContext, t.cancelContent = ctx, t.detail.cancel
			t.detail.cancel = nil
			now := time.Now()
			t.LastSyncedAt = now
			t.LastCheckedAt = now
			m.autoRefreshFailures = 0
			t.Issue = issue
			if d := t.JournalEdit; d != nil && !d.Submitting {
				d.Stale = true
				for i, j := range issue.Journals {
					if j.ID == d.Original.JournalID {
						d.Stale = issue.JournalRevision(i) != d.Original
						break
					}
				}
				if d.Stale {
					d.Err = "工单或评论已变更，无法提交。请复制需要保留的内容，取消后重新核对。"
				}
			}
			m.CacheIssue(issue)
			if t.Kind == TabIssue && issue.ID > 0 {
				m.CacheUser(issue.Author.ID, issue.Author.Name, "")
				m.CacheUser(issue.Assignee.ID, issue.Assignee.Name, "")
				for _, w := range issue.Watchers {
					m.CacheUser(w.ID, w.Name, "")
				}
				for _, j := range issue.Journals {
					m.CacheUser(j.User.ID, j.User.Name, "")
				}
				if issue.Project.ID > 0 {
					m.EnsureProjectUsers(issue.Project.ID)
				}
				var unknownIDs []int
				collectIDs := func(val any) {
					switch v := val.(type) {
					case []any:
						for _, el := range v {
							if id, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(el))); err == nil && id > 0 && m.Users[id] == "" {
								unknownIDs = append(unknownIDs, id)
							}
						}
					case []string:
						for _, s := range v {
							if id, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && id > 0 && m.Users[id] == "" {
								unknownIDs = append(unknownIDs, id)
							}
						}
					case string:
						for _, part := range strings.Split(strings.NewReplacer("、", ",", "，", ",").Replace(v), ",") {
							if id, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && id > 0 && m.Users[id] == "" {
								unknownIDs = append(unknownIDs, id)
							}
						}
					}
				}
				for _, f := range issue.Fields {
					fn := strings.TrimSpace(f.Name)
					if fn != "指派给(多人)" && fn != "指派给（多人）" {
						continue
					}
					collectIDs(f.Value)
				}
				for _, j := range issue.Journals {
					for _, d := range j.Details {
						if d.Property == "attr" && d.Name == "assigned_to_id" {
							collectIDs(d.Old)
							collectIDs(d.New)
						} else if d.Property == "cf" {
							for _, f := range issue.Fields {
								if strconv.Itoa(f.ID) == d.Name && (strings.TrimSpace(f.Name) == "指派给(多人)" || strings.TrimSpace(f.Name) == "指派给（多人）") {
									collectIDs(d.Old)
									collectIDs(d.New)
									break
								}
							}
						}
					}
				}
				if len(unknownIDs) > 0 {
					m.EnsureUserIDs(unknownIDs)
				}
				hasAt := strings.Contains(issue.Description, "@")
				if !hasAt {
					for _, j := range issue.Journals {
						if strings.Contains(j.Notes, "@") {
							hasAt = true
							break
						}
					}
				}
				missingCFDef := false
				for _, f := range issue.Fields {
					if f.ID > 0 {
						def, ok := m.Catalog.CustomFields[f.ID]
						if !ok || (def.Format == "" && len(def.Options) == 0 && len(def.PossibleValues) == 0) {
							missingCFDef = true
							break
						}
					}
				}
				if hasAt || missingCFDef {
					m.EnsureIssuePageMeta(issue.ID, issue.Project.ID, issue.Tracker.ID, hasAt)
				}
			}
			t.Wiki = wiki
			if t.Kind == TabIssue && issue.ID > 0 {
				t.Row.Title = issue.Subject
				t.Row.Project = issue.Project.Name
				t.Row.Kind = issue.Tracker.Name
				t.Row.State = issue.Status.Name
				t.Row.Priority = issue.Priority.Name
				t.Row.Owner = issue.Assignee.Name
				t.Row.Progress = issue.Progress
				t.Title = titleForRow(t.Row)
				m.LoadTabGitLab(t)
			} else if t.Kind == TabWiki && wiki.Title != "" {
				t.Row.Title = wiki.Title
				t.Title = wiki.Title
			}
		})
	}()
}

func (m *Model) TogglePin(key string) {
	t := m.findTab(key)
	if t == nil || t.Permanent() {
		return
	}
	t.Pinned = !t.Pinned
	var permanent, pinned, normal []*Tab
	for _, item := range m.Tabs {
		switch {
		case item.Permanent():
			permanent = append(permanent, item)
		case item.Pinned:
			pinned = append(pinned, item)
		default:
			normal = append(normal, item)
		}
	}
	m.Tabs = append(append(permanent, pinned...), normal...)
}

func (m *Model) recordClosed(t *Tab) {
	c := ClosedTab{
		Key:    t.Key,
		Kind:   t.Kind,
		Title:  t.Title,
		Row:    t.Row,
		Pinned: t.Pinned,
	}
	if t.Kind == TabIssueList {
		spec := t.ListSpec.Clone()
		c.ListSpec = &spec
		c.ListSourceURL = t.ListSourceURL
	}
	m.ClosedTabs = slices.DeleteFunc(m.ClosedTabs, func(item ClosedTab) bool { return item.Key == t.Key })
	m.ClosedTabs = append([]ClosedTab{c}, m.ClosedTabs...)
	if len(m.ClosedTabs) > maxClosed {
		m.ClosedTabs = m.ClosedTabs[:maxClosed]
	}
}

func (m *Model) pruneEmptyTabDrafts(t *Tab) {
	if t == nil {
		return
	}
	if t.Kind == TabWiki {
		if d := m.WikiDrafts[t.Key]; d != nil && !d.Open && !d.Submitting && d.Err == "" &&
			strings.TrimSpace(d.Text) == "" && strings.TrimSpace(d.Comments) == "" && len(d.Attachments) == 0 {
			delete(m.WikiDrafts, t.Key)
		}
		return
	}
	if t.Kind != TabIssue {
		return
	}
	issueID := t.Issue.ID
	if issueID <= 0 {
		issueID = t.Row.ID
	}
	if issueID <= 0 {
		return
	}
	if d := m.CommentDrafts[issueID]; d != nil && !d.Submitting && d.Err == "" &&
		strings.TrimSpace(d.Notes) == "" && len(d.Attachments) == 0 {
		delete(m.CommentDrafts, issueID)
	}
	if d := m.EditDrafts[issueID]; d != nil && !d.Open && !d.Submitting && d.Base.ID == 0 && d.Err == "" {
		delete(m.EditDrafts, issueID)
	}
	if d := m.TimeDrafts[issueID]; d != nil && !d.Open && !d.Submitting && d.Err == "" &&
		strings.TrimSpace(d.Hours) == "" && strings.TrimSpace(d.Comments) == "" {
		delete(m.TimeDrafts, issueID)
	}
	if d := m.RelationDrafts[issueID]; d != nil && !d.Open && !d.Submitting && d.Err == "" &&
		strings.TrimSpace(d.TargetText) == "" {
		delete(m.RelationDrafts, issueID)
	}
}

func (m *Model) CloseTab(key string, force bool) bool {
	idx := -1
	for i, t := range m.Tabs {
		if t.Key == key {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	t := m.Tabs[idx]
	if t.Permanent() || (t.Pinned && !force) {
		return false
	}
	t.stopTasks()
	m.recordClosed(t)
	m.Tabs = slices.Delete(m.Tabs, idx, idx+1)
	m.mru = slices.DeleteFunc(m.mru, func(k string) bool { return k == key })
	m.pruneEmptyTabDrafts(t)

	if m.ActiveKey == key {
		nextKey := ""
		for i := len(m.mru) - 1; i >= 0; i-- {
			if m.mru[i] == SearchKey || m.findTab(m.mru[i]) != nil {
				nextKey = m.mru[i]
				break
			}
		}
		if nextKey == "" {
			if idx < len(m.Tabs) {
				nextKey = m.Tabs[idx].Key
			} else if len(m.Tabs) > 0 {
				nextKey = m.Tabs[len(m.Tabs)-1].Key
			}
		}
		m.ActiveKey = nextKey
	}
	if len(m.Tabs) == 0 {
		m.OpenDashboard()
	}
	return true
}

func (m *Model) CloseOtherUnpinned(keepKey string) int {
	var toClose []string
	for _, t := range m.Tabs {
		if t.Key != keepKey && !t.Pinned && !t.Permanent() {
			toClose = append(toClose, t.Key)
		}
	}
	closed := 0
	for _, k := range toClose {
		if m.CloseTab(k, false) {
			closed++
		}
	}
	if m.findTab(keepKey) != nil {
		m.ActivateTab(keepKey)
	}
	return closed
}

func (m *Model) CloseRightUnpinned(key string) int {
	idx := -1
	for i, t := range m.Tabs {
		if t.Key == key {
			idx = i
			break
		}
	}
	if idx < 0 || idx+1 >= len(m.Tabs) {
		return 0
	}
	var toClose []string
	for _, t := range m.Tabs[idx+1:] {
		if !t.Pinned && !t.Permanent() {
			toClose = append(toClose, t.Key)
		}
	}
	closed := 0
	for _, k := range toClose {
		if m.CloseTab(k, false) {
			closed++
		}
	}
	return closed
}

func (m *Model) CloseAllUnpinned() int {
	var toClose []string
	for _, t := range m.Tabs {
		if !t.Pinned && !t.Permanent() {
			toClose = append(toClose, t.Key)
		}
	}
	closed := 0
	for _, k := range toClose {
		if m.CloseTab(k, false) {
			closed++
		}
	}
	return closed
}

func (m *Model) ReopenClosed(index int) *Tab {
	if index < 0 || index >= len(m.ClosedTabs) {
		return nil
	}
	c := m.ClosedTabs[index]
	m.ClosedTabs = slices.Delete(m.ClosedTabs, index, index+1)
	switch c.Kind {
	case TabDashboard:
		return m.OpenDashboard()
	case TabIssue, TabWiki:
		t := m.OpenRow(c.Row, false)
		if t != nil && c.Pinned && !t.Pinned {
			m.TogglePin(t.Key)
		}
		return t
	case TabIssueList:
		if c.ListSpec == nil {
			return nil
		}
		t := m.OpenIssueList(*c.ListSpec, c.ListSourceURL, false)
		if t != nil && c.Pinned && !t.Pinned {
			m.TogglePin(t.Key)
		}
		return t
	default:
		return nil
	}
}

func (m *Model) ClearClosedTabs() {
	m.ClosedTabs = nil
}

func (m *Model) TabWebURL(t *Tab) string {
	if t == nil {
		return ""
	}
	c := m.MediaClient()
	if c == nil {
		return ""
	}
	switch t.Kind {
	case TabIssue:
		return c.WebURL(r.Row{ID: t.Row.ID})
	case TabWiki:
		row := t.Row
		if strings.TrimSpace(row.Wiki) == "" && t.Wiki.Title != "" {
			row.Wiki = t.Wiki.Title
		}
		return c.WebURL(row)
	case TabIssueList:
		if strings.TrimSpace(t.ListSourceURL) != "" {
			return strings.TrimSpace(t.ListSourceURL)
		}
		return t.ListSpec.WebURL(c.Base())
	default:
		return ""
	}
}
