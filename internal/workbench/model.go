// Package workbench manages session, tabs, workspace widgets, and search state independently of the UI.
package workbench

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
	"reddesk/internal/store"
)

type task struct {
	cancel context.CancelFunc
	seq    uint64
}

func (t *task) stop() {
	if t.cancel != nil {
		t.cancel()
	}
	t.seq++
}

func (t *task) begin(parent context.Context) (context.Context, uint64) {
	t.stop()
	ctx, cancel := context.WithCancel(parent)
	t.cancel = cancel
	return ctx, t.seq
}

type reader interface {
	Search(context.Context, r.Query, int) (r.Page, error)
	Issue(context.Context, int) (r.Issue, error)
	Wiki(context.Context, r.Row) (r.Wiki, error)
	ProjectOptions(context.Context, int) r.ProjectCatalog
	TrackerCustomFields(context.Context, int, int) []r.Ref
	TrackerFormMeta(context.Context, int, int, int) (r.IssuePageMeta, []r.Ref)
	IssueBriefs(context.Context, []int) map[int]r.IssueBrief
	UsersByIDs(context.Context, []int) map[int]r.User
	UserAvatar(context.Context, int, string) ([]byte, error)
	TimeEntries(context.Context, string, string) ([]r.TimeEntry, error)
	ParseLink(string) (r.Row, bool)
	UploadAttachment(context.Context, string, []byte) (r.UploadToken, error)
	AddComment(context.Context, int, string, bool, []r.UploadToken) error
	UpdateIssue(context.Context, int, string, r.IssuePatch) error
	CreateIssue(context.Context, r.CreateIssueRequest) (r.Issue, error)
	CreateTimeEntry(context.Context, r.CreateTimeEntryRequest) (r.TimeEntry, error)
	UpdateTimeEntry(context.Context, r.UpdateTimeEntryRequest) error
	DeleteTimeEntry(context.Context, int) error
	UpdateWiki(context.Context, r.UpdateWikiRequest) error
	FetchIssuePageMeta(context.Context, int) (r.IssuePageMeta, error)
	ToggleChecklistItem(context.Context, int, int, string, bool) error
	CreateRelation(context.Context, int, int, string) (r.Relation, error)
}

type SearchBucket struct {
	task
	Rows          []r.Row
	filtered      []r.Row
	filteredCount int
	filteredTerm  string
	Total, Offset int
	More, Busy    bool
	Err           string
	ListVersion   uint64
}

func (b *SearchBucket) reset() {
	b.Rows = nil
	b.filtered = nil
	b.filteredCount = 0
	b.filteredTerm = ""
	b.Total = 0
	b.Offset = 0
	b.More = false
	b.Err = ""
	b.ListVersion++
}

// FilteredRows caches the loaded-page filter so rendering a frame does not rescan rows.
func (b *SearchBucket) FilteredRows(local string) []r.Row {
	if local == "" {
		return b.Rows
	}
	if b.filteredTerm == local && b.filteredCount == len(b.Rows) {
		return b.filtered
	}
	b.filteredTerm = local
	b.filteredCount = len(b.Rows)
	b.filtered = nil
	term := strings.ToLower(strings.TrimSpace(local))
	for _, x := range b.Rows {
		text := strings.Join([]string{x.Title, x.Owner, x.State, x.Priority, x.Project, x.Kind}, " ")
		if x.ID != 0 {
			text += " #" + strconv.Itoa(x.ID)
		}
		if strings.Contains(strings.ToLower(text), term) {
			b.filtered = append(b.filtered, x)
		}
	}
	return b.filtered
}

// Model belongs to the window thread. Only post delivers worker results.
type Model struct {
	post                            postFunc
	ctx                             context.Context
	connect, projectOpt, trackerOpt task
	timeEditLookup                  task
	fixture                         *r.Client
	client                          reader
	Base, Key, Username, Err        string
	UserID                          int
	UserAvatar                      []byte
	UserAvatarVer                   int
	Connecting, Remember            bool
	saved                           bool
	Catalog                         r.Catalog
	CatalogDone                     bool
	ProjectCatalog                  r.ProjectCatalog
	ProjectCatalogID                int
	TrackerFields                   map[string][]r.Ref
	TrackerSchemas                  map[string]r.IssuePageMeta
	IssueSchemas                    map[int]r.IssuePageMeta
	trackerLoading                  string
	LastNewProjectID                int
	IssueRefs                       map[int]r.IssueBrief
	IssueRefVer                     int
	issueRefOrder                   []int
	issueRefMissing                 map[int]bool
	issueRefLoading                 map[int]bool
	issueRefPending                 map[int]bool
	issueRefTimer                   *time.Timer
	Users                           map[int]string
	UserLogins                      map[string]string
	UserVer                         int
	loadedProjUsers                 map[int]bool
	userLoading                     map[int]bool
	userMissing                     map[int]bool
	userLoginLoaded                 map[int]bool
	ProjectAllVersions              map[int]map[int]string
	ProjectCategories               map[int]map[int]string
	fetchedMetaTrackers             map[string]bool
	fetchedMetaIssues               map[int]bool
	checklistBusy                   map[int]bool
	RelationDrafts                  map[int]*RelationDraft
	file                            store.File
	workspaceFile                   store.WorkspaceStore
	Presets                         []store.Preset
	Widgets                         []store.Widget
	WidgetStates                    map[string]*WidgetData
	Message                         string
	Query, Applied                  r.Query
	Local                           string
	IssueResults                    SearchBucket
	WikiResults                     SearchBucket
	SearchRan                       bool
	ActivePreset                    string
	SearchSnapshots                 map[string]SearchSnapshot
	searchSnapshotOrder             []string
	Tabs                            []*Tab
	ActiveKey                       string
	mru                             []string
	ClosedTabs                      []ClosedTab
	NavBack                         []NavEntry
	NavForward                      []NavEntry
	CommentDrafts                   map[int]*CommentDraft
	EditDrafts                      map[int]*IssueEditDraft
	WikiDrafts                      map[string]*WikiEditDraft
	TimeDrafts                      map[int]*TimeEntryDraft
	TimeEdit                        *TimeEntryEditDraft
	NewIssue                        *NewIssueDraft
	uploadSeq                       uint64
	gitlabFixture                   *gitlab.Client
	gitlabFixtureCfg                gitlab.Config
	gitlabClient                    gitlabReader
	gitlabFile                      store.GitLabFile
	gitlabAccountKey                string
	GitLabConfig                    gitlab.Config
	GitLabToken                     string
	GitLabTokenSaved                bool
	GitLabTestBusy                  bool
	GitLabTestMsg                   string
	GitLabTestErr                   string
	gitlabTestTask                  task
	GitLabLister                    *GitLabListerState
	gitlabListerCache               map[int]*GitLabListerCache
	gitlabListerTask                task
	autoRefreshInterval             time.Duration
	windowActive                    bool
	windowMinimized                 bool
	autoRefreshFailures             int
	autoRefreshCancel               context.CancelFunc
	autoProbeTask                   task
}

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

type postFunc = func(func()) bool

func New(ctx context.Context, post func(func()) bool, base, key string, fixture *r.Client) *Model {
	return &Model{
		ctx:                 ctx,
		post:                post,
		Base:                base,
		Key:                 key,
		fixture:             fixture,
		WidgetStates:        make(map[string]*WidgetData),
		SearchSnapshots:     make(map[string]SearchSnapshot),
		CommentDrafts:       make(map[int]*CommentDraft),
		EditDrafts:          make(map[int]*IssueEditDraft),
		WikiDrafts:          make(map[string]*WikiEditDraft),
		TimeDrafts:          make(map[int]*TimeEntryDraft),
		TrackerFields:       make(map[string][]r.Ref),
		TrackerSchemas:      make(map[string]r.IssuePageMeta),
		IssueSchemas:        make(map[int]r.IssuePageMeta),
		IssueRefs:           make(map[int]r.IssueBrief),
		issueRefMissing:     make(map[int]bool),
		issueRefLoading:     make(map[int]bool),
		issueRefPending:     make(map[int]bool),
		Users:               make(map[int]string),
		UserLogins:          make(map[string]string),
		loadedProjUsers:     make(map[int]bool),
		userLoading:         make(map[int]bool),
		userMissing:         make(map[int]bool),
		userLoginLoaded:     make(map[int]bool),
		ProjectAllVersions:  make(map[int]map[int]string),
		ProjectCategories:   make(map[int]map[int]string),
		fetchedMetaTrackers: make(map[string]bool),
		fetchedMetaIssues:   make(map[int]bool),
		checklistBusy:       make(map[int]bool),
		RelationDrafts:      make(map[int]*RelationDraft),
		gitlabListerCache:   make(map[int]*GitLabListerCache),
		windowActive:        true,
	}
}

func (m *Model) Connected() bool { return m.client != nil }
func (m *Model) Mock() bool      { return m.fixture != nil }

func (m *Model) Disconnect(msg string) {
	m.connect.stop()
	m.projectOpt.stop()
	m.trackerOpt.stop()
	m.timeEditLookup.stop()
	m.gitlabTestTask.stop()
	m.gitlabListerTask.stop()
	m.autoProbeTask.stop()
	if m.autoRefreshCancel != nil {
		m.autoRefreshCancel()
		m.autoRefreshCancel = nil
	}
	if m.issueRefTimer != nil {
		m.issueRefTimer.Stop()
		m.issueRefTimer = nil
	}
	m.IssueResults.stop()
	m.WikiResults.stop()
	for _, tab := range m.Tabs {
		tab.detail.stop()
		tab.gitlabTask.stop()
	}
	for _, ws := range m.WidgetStates {
		ws.task.stop()
	}
	// Keep generation counters so even a late result for the same account is rejected.
	*m = Model{
		ctx:                 m.ctx,
		post:                m.post,
		Base:                m.Base,
		Err:                 msg,
		fixture:             m.fixture,
		gitlabFixture:       m.gitlabFixture,
		gitlabFixtureCfg:    m.gitlabFixtureCfg,
		connect:             m.connect,
		projectOpt:          m.projectOpt,
		trackerOpt:          m.trackerOpt,
		timeEditLookup:      m.timeEditLookup,
		gitlabTestTask:      m.gitlabTestTask,
		gitlabListerTask:    m.gitlabListerTask,
		WidgetStates:        make(map[string]*WidgetData),
		SearchSnapshots:     make(map[string]SearchSnapshot),
		CommentDrafts:       make(map[int]*CommentDraft),
		EditDrafts:          make(map[int]*IssueEditDraft),
		WikiDrafts:          make(map[string]*WikiEditDraft),
		TimeDrafts:          make(map[int]*TimeEntryDraft),
		TrackerFields:       make(map[string][]r.Ref),
		TrackerSchemas:      make(map[string]r.IssuePageMeta),
		IssueSchemas:        make(map[int]r.IssuePageMeta),
		IssueRefs:           make(map[int]r.IssueBrief),
		issueRefMissing:     make(map[int]bool),
		issueRefLoading:     make(map[int]bool),
		issueRefPending:     make(map[int]bool),
		Users:               make(map[int]string),
		UserLogins:          make(map[string]string),
		loadedProjUsers:     make(map[int]bool),
		userLoading:         make(map[int]bool),
		userMissing:         make(map[int]bool),
		userLoginLoaded:     make(map[int]bool),
		ProjectAllVersions:  make(map[int]map[int]string),
		ProjectCategories:   make(map[int]map[int]string),
		fetchedMetaTrackers: make(map[string]bool),
		fetchedMetaIssues:   make(map[int]bool),
		checklistBusy:       make(map[int]bool),
		RelationDrafts:      make(map[int]*RelationDraft),
		gitlabListerCache:   make(map[int]*GitLabListerCache),
		autoRefreshInterval: m.autoRefreshInterval,
		windowActive:        m.windowActive,
		windowMinimized:     m.windowMinimized,
	}
}

// RestoreSession is only used on interactive launches without injected credentials.
func (m *Model) RestoreSession() {
	m.Remember = true
	m.Connecting = true
	ctx, seq := m.connect.begin(m.ctx)
	post := m.post
	go func() {
		s := store.Restore(ctx)
		post(func() {
			if seq != m.connect.seq {
				return
			}
			m.Connecting = false
			if s.Key != "" {
				m.Base, m.Key, m.saved = s.Base, s.Key, true
				m.login(true)
			}
		})
	}()
}

func (m *Model) SaveTabsForUpdate() error {
	if !m.Connected() || m.UserID <= 0 {
		return nil
	}
	base := m.Base
	if m.fixture != nil && base == "" {
		base = "mock"
	}
	saved := make([]store.SavedTab, 0, len(m.Tabs))
	for _, t := range m.Tabs {
		st := store.SavedTab{
			Key:    t.Key,
			Title:  t.Title,
			Row:    t.Row,
			Pinned: t.Pinned,
		}
		switch t.Kind {
		case TabDashboard:
			st.Kind = "dashboard"
		case TabIssue:
			if t.Row.ID <= 0 {
				continue
			}
			st.Kind = "issue"
			st.Row = t.Row
		case TabWiki:
			if t.Row.Project == "" || t.Row.Wiki == "" {
				continue
			}
			st.Kind = "wiki"
			st.Row = t.Row
		default:
			continue
		}
		saved = append(saved, st)
	}
	return store.SaveUpdateTabs(base, m.UserID, m.ActiveKey, saved)
}

func (m *Model) restoreUpdateTabs(base string, userID int) {
	snap, ok := store.ConsumeUpdateTabs(base, userID)
	if !ok {
		return
	}
	for _, st := range snap.Tabs {
		switch st.Kind {
		case "issue":
			if st.Row.ID > 0 {
				t := m.OpenRow(st.Row, false)
				if t != nil {
					t.Pinned = st.Pinned
				}
			}
		case "wiki":
			if st.Row.Project != "" && st.Row.Wiki != "" {
				t := m.OpenRow(st.Row, false)
				if t != nil {
					t.Pinned = st.Pinned
				}
			}
		}
	}
	switch {
	case snap.ActiveKey == SearchKey:
		m.OpenSearch()
	case snap.ActiveKey != "" && m.findTab(snap.ActiveKey) != nil:
		m.ActivateTab(snap.ActiveKey)
	default:
		m.OpenDashboard()
	}
}

func (m *Model) Logout(msg string) {
	saved := m.saved
	m.Disconnect(msg)
	m.Remember = true
	if !saved {
		return
	}
	m.Connecting = true
	ctx, seq := m.connect.begin(m.ctx)
	post := m.post
	go func() {
		err := store.Forget(ctx)
		post(func() {
			if seq != m.connect.seq {
				return
			}
			m.Connecting = false
			if err != nil {
				m.Err = "清除登录信息失败，请在系统密钥环中删除 RedDesk"
			}
		})
	}()
}

func (m *Model) Login() { m.login(false) }

func (m *Model) login(restoring bool) {
	if m.Connecting {
		return
	}
	c := m.fixture
	var e error
	if c == nil {
		c, e = r.New(m.Base, m.Key)
	}
	if e != nil {
		m.Err = e.Error()
		return
	}
	session := store.Session{Base: c.Base(), Key: strings.TrimSpace(m.Key)}
	remember, saved := m.Remember && !m.Mock(), m.saved
	m.Key = ""
	m.Err = ""
	m.Connecting = true
	ctx, seq := m.connect.begin(m.ctx)
	post := m.post
	go func() {
		u, err := c.Me(ctx)
		var saveErr error
		if err == nil && remember && !restoring {
			saveErr = session.Save(ctx)
		}
		if err == nil && !remember && saved {
			saveErr = store.Forget(ctx)
		}
		session.Key = ""
		post(func() {
			if m.connect.seq != seq {
				return
			}
			m.Connecting = false
			if err != nil {
				if restoring && errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				m.Err = err.Error()
				return
			}
			m.saved = remember && saveErr == nil || saved && saveErr != nil
			if saveErr != nil {
				m.Message = "系统密钥环不可用，未能更新登录信息"
			}
			m.client = c
			m.UserID = u.ID
			m.Username = strings.TrimSpace(u.Lastname + u.Firstname)
			if m.Username == "" {
				m.Username = u.Login
			}
			m.CacheUser(u.ID, m.Username, u.Login)
			var loadErr error
			base := c.Base()
			if m.Mock() {
				base = "mock"
			}
			m.file, loadErr = store.Account(base, u.ID)
			if loadErr == nil {
				m.Presets, loadErr = m.file.Load()
			}
			if loadErr != nil {
				m.file = ""
				m.Message = "预设读取失败，已暂停写入"
			}

			var wsErr error
			m.workspaceFile, wsErr = store.WorkspaceFile(base, u.ID)
			if wsErr == nil {
				m.Widgets, wsErr = m.workspaceFile.Load()
			}
			if wsErr != nil {
				m.workspaceFile = ""
				m.Widgets = store.DefaultWidgets()
			}

			m.Query = r.Query{}
			m.Applied = r.Query{}
			m.loadGitLabConfig(base, u.ID)
			m.OpenDashboard()
			m.restoreUpdateTabs(base, u.ID)
			m.RefreshAllWidgets()
		})
		if err != nil {
			return
		}
		avatarData, avatarErr := c.UserAvatar(ctx, u.ID, u.AvatarURL)
		if avatarErr == nil && len(avatarData) > 0 {
			post(func() {
				if m.connect.seq == seq && m.client == c {
					m.UserAvatar = avatarData
					m.UserAvatarVer++
				}
			})
		}
		catalog := c.Catalog(ctx)
		post(func() {
			if m.connect.seq == seq && m.client == c {
				m.Catalog = catalog
				m.CatalogDone = true
			}
		})
	}()
}

// RunSearch queries issue and/or wiki buckets depending on target ("all", "issues", "wiki").
func (m *Model) ClearSearch() {
	m.IssueResults.stop()
	m.WikiResults.stop()
	m.IssueResults.Busy = false
	m.WikiResults.Busy = false
	m.IssueResults.reset()
	m.WikiResults.reset()
	if m.SearchSnapshots != nil {
		delete(m.SearchSnapshots, m.ActivePreset)
	}
	m.ActivePreset = ""
	m.Query = r.Query{}
	m.Applied = r.Query{}
	m.Local = ""
	m.SearchRan = false
}

func (m *Model) RunSearch(target string, next bool) {
	c := m.client
	if c == nil {
		return
	}
	if !next {
		q := m.Query.Clone()
		if m.ActivePreset != "" {
			matches := false
			for _, p := range m.Presets {
				if p.Name == m.ActivePreset && p.Query.Equal(q) {
					matches = true
					break
				}
			}
			if !matches {
				m.ActivePreset = ""
			}
		}
		m.Applied = q.Clone()
		m.Local = ""
		m.SearchRan = true

		term := strings.TrimSpace(q.Text)
		if isDirectTarget(c, term) {
			m.runBucket(&m.IssueResults, q, false, true)
			m.WikiResults.stop()
			m.WikiResults.Busy = false
			m.WikiResults.reset()
			if strings.Contains(term, "://") {
				if row, ok := c.ParseLink(term); ok && row.Wiki != "" {
					m.IssueResults.stop()
					m.IssueResults.Busy = false
					m.IssueResults.reset()
					m.WikiResults.Rows = []r.Row{row}
					m.WikiResults.Total = 1
					m.WikiResults.Offset = 1
					m.OpenRow(row, false)
					return
				}
			}
			return
		}

		if target == "all" || target == "issues" {
			iq := q.Clone()
			iq.Wiki = false
			m.runBucket(&m.IssueResults, iq, false, false)
		}
		if target == "all" || target == "wiki" {
			if term != "" || (len(q.Projects) == 1 && q.Projects[0] > 0) {
				wq := q.Clone()
				wq.Wiki = true
				m.runBucket(&m.WikiResults, wq, false, false)
			} else {
				m.WikiResults.stop()
				m.WikiResults.Busy = false
				m.WikiResults.reset()
			}
		}
		return
	}

	switch target {
	case "issues":
		iq := m.Applied.Clone()
		iq.Wiki = false
		m.runBucket(&m.IssueResults, iq, true, false)
	case "wiki":
		wq := m.Applied.Clone()
		wq.Wiki = true
		m.runBucket(&m.WikiResults, wq, true, false)
	}
}

func isDirectTarget(c reader, term string) bool {
	if term == "" {
		return false
	}
	if strings.Contains(term, "://") {
		_, ok := c.ParseLink(term)
		return ok
	}
	id, err := strconv.Atoi(strings.TrimPrefix(term, "#"))
	return err == nil && id > 0
}

func (m *Model) runBucket(b *SearchBucket, q r.Query, next, openDirect bool) {
	c := m.client
	ctx, seq := b.begin(m.ctx)
	post := m.post
	off := 0
	if next {
		off = b.Offset
	} else {
		b.reset()
	}
	b.Busy = true
	b.Err = ""
	go func() {
		p, err := c.Search(ctx, q, off)
		for tries := 1; err == nil && len(p.Rows) == 0 && p.More && tries < 3; tries++ {
			p, err = c.Search(ctx, q, p.Next)
		}
		post(func() {
			if seq != b.seq || m.client != c {
				return
			}
			b.Busy = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				if errors.Is(err, r.Status(403)) {
					b.reset()
				}
				b.Err = err.Error()
				return
			}
			seen := make(map[string]bool, len(b.Rows))
			for _, x := range b.Rows {
				seen[x.Key()] = true
			}
			for _, x := range p.Rows {
				if !seen[x.Key()] {
					b.Rows = append(b.Rows, x)
					seen[x.Key()] = true
				}
			}
			b.Total = p.Total
			b.Offset = p.Next
			b.More = p.More
			m.CacheRows(p.Rows)
			if openDirect && len(p.Rows) == 1 {
				m.OpenRow(p.Rows[0], false)
			}
		})
	}()
}

const (
	maxSearchSnapshots = 8
	maxIssueSchemas    = 128
)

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

func (m *Model) LoadProjectOptions(projectID int) {
	if projectID <= 0 || m.client == nil {
		m.projectOpt.stop()
		m.ProjectCatalog = r.ProjectCatalog{}
		m.ProjectCatalogID = 0
		return
	}
	if m.ProjectCatalogID == projectID {
		return
	}
	m.ProjectCatalog = r.ProjectCatalog{}
	m.ProjectCatalogID = projectID
	c := m.client
	ctx, seq := m.projectOpt.begin(m.ctx)
	post := m.post
	go func() {
		cat := c.ProjectOptions(ctx, projectID)
		post(func() {
			if m.projectOpt.seq != seq || m.client != c || m.ProjectCatalogID != projectID {
				return
			}
			m.ProjectCatalog = cat
			m.CacheProjectMembers(cat.Members)
			m.CacheProjectMeta(projectID, cat)
		})
	}()
}

// CacheProjectMeta 缓存指定项目的全量版本（含已关闭/锁定）与类别映射，用于动态历史翻译。
func (m *Model) CacheProjectMeta(projectID int, cat r.ProjectCatalog) {
	if projectID <= 0 {
		return
	}
	if m.ProjectAllVersions == nil {
		m.ProjectAllVersions = make(map[int]map[int]string)
	}
	if m.ProjectCategories == nil {
		m.ProjectCategories = make(map[int]map[int]string)
	}
	if len(cat.AllVersions) > 0 {
		vm := make(map[int]string, len(cat.AllVersions))
		for _, v := range cat.AllVersions {
			if v.ID > 0 && strings.TrimSpace(v.Name) != "" {
				vm[v.ID] = v.Name
			}
		}
		m.ProjectAllVersions[projectID] = vm
	}
	if len(cat.Categories) > 0 {
		cm := make(map[int]string, len(cat.Categories))
		for _, c := range cat.Categories {
			if c.ID > 0 && strings.TrimSpace(c.Name) != "" {
				cm[c.ID] = c.Name
			}
		}
		m.ProjectCategories[projectID] = cm
	}
}

// MergeCustomFieldDefs 将从 HTML 页面提取的通用自定义字段定义（选项/类型/多选）合并入全局缓存。
// 注意：不再将单个 tracker 的 Required 标志写入全局 Catalog，避免跨跟踪类型误标必填。
func (m *Model) MergeCustomFieldDefs(defs map[int]r.CustomFieldDef) {
	if len(defs) == 0 {
		return
	}
	if m.Catalog.CustomFields == nil {
		m.Catalog.CustomFields = make(map[int]r.CustomFieldDef, len(defs))
	}
	for id, def := range defs {
		if id <= 0 {
			continue
		}
		cur := m.Catalog.CustomFields[id]
		if cur.ID == 0 {
			cur.ID = id
		}
		if cur.Name == "" && def.Name != "" {
			cur.Name = def.Name
		}
		if cur.Format == "" && def.Format != "" {
			cur.Format = def.Format
		}
		if len(cur.Options) == 0 && len(def.Options) > 0 {
			cur.Options = slices.Clone(def.Options)
		}
		if len(cur.PossibleValues) == 0 && len(def.PossibleValues) > 0 {
			cur.PossibleValues = slices.Clone(def.PossibleValues)
		}
		if def.Multiple {
			cur.Multiple = true
		}
		m.Catalog.CustomFields[id] = cur
	}
	patchInputs := func(list []CustomFieldInput) {
		for i := range list {
			def, ok := m.Catalog.CustomFields[list[i].ID]
			if !ok {
				continue
			}
			if list[i].Name == "" && def.Name != "" {
				list[i].Name = def.Name
			}
			if list[i].Format == "" && def.Format != "" {
				list[i].Format = def.Format
			}
			if len(list[i].Options) == 0 && len(def.Options) > 0 {
				list[i].Options = slices.Clone(def.Options)
			}
			if len(list[i].PossibleValues) == 0 && len(def.PossibleValues) > 0 {
				list[i].PossibleValues = slices.Clone(def.PossibleValues)
			}
			if def.Multiple {
				list[i].Multiple = true
			}
		}
	}
	for _, d := range m.EditDrafts {
		if d != nil {
			patchInputs(d.CustomFields)
		}
	}
	if m.NewIssue != nil {
		patchInputs(m.NewIssue.CustomFields)
	}
}

func (m *Model) trackerSchemaKey(projectID, trackerID, statusID int) string {
	if statusID > 0 {
		return strconv.Itoa(projectID) + ":" + strconv.Itoa(trackerID) + ":" + strconv.Itoa(statusID)
	}
	return m.TrackerFieldKey(projectID, trackerID)
}

func (m *Model) storeIssueSchema(issueID, projectID, trackerID int, meta r.IssuePageMeta) {
	if m.IssueSchemas == nil {
		m.IssueSchemas = make(map[int]r.IssuePageMeta)
	}
	if m.TrackerSchemas == nil {
		m.TrackerSchemas = make(map[string]r.IssuePageMeta)
	}
	if issueID > 0 {
		if len(m.IssueSchemas) >= maxIssueSchemas {
			alive := make(map[int]bool, len(m.Tabs)+len(m.EditDrafts)+1)
			alive[issueID] = true
			for _, t := range m.Tabs {
				if t != nil && t.Issue.ID > 0 {
					alive[t.Issue.ID] = true
				}
			}
			for id, d := range m.EditDrafts {
				if d != nil && (d.Open || d.Submitting || d.Base.ID > 0) {
					alive[id] = true
				}
			}
			for id := range m.IssueSchemas {
				if !alive[id] {
					delete(m.IssueSchemas, id)
					delete(m.fetchedMetaIssues, id)
				}
			}
		}
		m.IssueSchemas[issueID] = meta
	}
	effTracker := trackerID
	if meta.TrackerID > 0 {
		effTracker = meta.TrackerID
	}
	if projectID > 0 && effTracker > 0 {
		if meta.StatusID > 0 {
			m.TrackerSchemas[m.trackerSchemaKey(projectID, effTracker, meta.StatusID)] = meta
		}
		if _, exists := m.TrackerSchemas[m.TrackerFieldKey(projectID, effTracker)]; !exists {
			m.TrackerSchemas[m.TrackerFieldKey(projectID, effTracker)] = meta
		}
	}
}

// EnsureIssuePageMeta 异步从同源工单 HTML 页补充表单元数据、自定义字段定义和 @mention 用户映射。
func (m *Model) EnsureIssuePageMeta(issueID, projectID, trackerID int, needMentions bool) {
	c := m.client
	if c == nil || issueID <= 0 {
		return
	}
	if m.fetchedMetaIssues == nil {
		m.fetchedMetaIssues = make(map[int]bool)
	}
	if m.fetchedMetaTrackers == nil {
		m.fetchedMetaTrackers = make(map[string]bool)
	}
	trackerKey := ""
	if projectID > 0 && trackerID > 0 {
		trackerKey = m.TrackerFieldKey(projectID, trackerID)
	}
	needIssue := (needMentions || m.IssueSchemas[issueID].CustomFields == nil) && !m.fetchedMetaIssues[issueID]
	needTracker := trackerKey != "" && !m.fetchedMetaTrackers[trackerKey]
	if !needIssue && !needTracker {
		return
	}
	if needIssue {
		m.fetchedMetaIssues[issueID] = true
	}
	if needTracker {
		m.fetchedMetaTrackers[trackerKey] = true
	}
	ctx := m.ctx
	post := m.post
	go func() {
		meta, err := c.FetchIssuePageMeta(ctx, issueID)
		if err != nil {
			return
		}
		post(func() {
			if m.client != c {
				return
			}
			if len(meta.CustomFields) > 0 {
				m.MergeCustomFieldDefs(meta.CustomFields)
			}
			if len(meta.CustomFields) > 0 || len(meta.CoreFields) > 0 || len(meta.AllowedStatuses) > 0 {
				m.storeIssueSchema(issueID, projectID, trackerID, meta)
				m.SyncEditDraftSchemas()
			}
			for uid, name := range meta.Users {
				m.CacheUser(uid, name, "")
			}
			if len(meta.MentionUserIDs) > 0 {
				m.EnsureUserLogins(meta.MentionUserIDs)
			}
		})
	}()
}

func (m *Model) ensureUserMaps() {
	if m.Users == nil {
		m.Users = make(map[int]string)
	}
	if m.UserLogins == nil {
		m.UserLogins = make(map[string]string)
	}
	if m.loadedProjUsers == nil {
		m.loadedProjUsers = make(map[int]bool)
	}
	if m.userLoading == nil {
		m.userLoading = make(map[int]bool)
	}
	if m.userMissing == nil {
		m.userMissing = make(map[int]bool)
	}
	if m.userLoginLoaded == nil {
		m.userLoginLoaded = make(map[int]bool)
	}
}

// CacheUser 写入单条用户 ID 与登录名映射。
func (m *Model) CacheUser(id int, name, login string) {
	m.ensureUserMaps()
	changed := false
	name = strings.TrimSpace(name)
	login = strings.ToLower(strings.TrimSpace(login))
	if id > 0 && name != "" && m.Users[id] != name {
		m.Users[id] = name
		delete(m.userMissing, id)
		changed = true
	}
	if id > 0 && login != "" {
		m.userLoginLoaded[id] = true
	}
	if login != "" && name != "" && m.UserLogins[login] != name {
		m.UserLogins[login] = name
		changed = true
	}
	if changed {
		m.UserVer++
	}
}

// CacheProjectMembers 将项目成员合并进全局用户姓名缓存。
func (m *Model) CacheProjectMembers(members []r.Ref) {
	m.ensureUserMaps()
	changed := false
	for _, mem := range members {
		name := strings.TrimSpace(mem.Name)
		if mem.ID > 0 && name != "" && m.Users[mem.ID] != name {
			m.Users[mem.ID] = name
			delete(m.userMissing, mem.ID)
			changed = true
		}
	}
	if changed {
		m.UserVer++
	}
}

// EnsureProjectUsers 对每个项目只拉取一次成员列表，补齐指派给(多人)等字段姓名解析。
func (m *Model) EnsureProjectUsers(projectID int) {
	c := m.client
	if c == nil || projectID <= 0 {
		return
	}
	m.ensureUserMaps()
	if m.loadedProjUsers[projectID] {
		return
	}
	m.loadedProjUsers[projectID] = true
	ctx := m.ctx
	post := m.post
	go func() {
		cat := c.ProjectOptions(ctx, projectID)
		post(func() {
			if m.client != c {
				return
			}
			m.CacheProjectMembers(cat.Members)
			m.CacheProjectMeta(projectID, cat)
		})
	}()
}

// EnsureUserLogins 异步补拉尚未取得登录名的用户（即使姓名已在缓存中），供 @mention 转换使用。
func (m *Model) EnsureUserLogins(ids []int) {
	c := m.client
	if c == nil || len(ids) == 0 {
		return
	}
	m.ensureUserMaps()
	var missing []int
	seen := make(map[int]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if m.userLoginLoaded[id] || m.userLoading[id] || m.userMissing[id] {
			continue
		}
		m.userLoading[id] = true
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return
	}
	ctx := m.ctx
	post := m.post
	go func() {
		found := c.UsersByIDs(ctx, missing)
		post(func() {
			if m.client != c {
				return
			}
			m.ensureUserMaps()
			for _, id := range missing {
				delete(m.userLoading, id)
				if u, ok := found[id]; ok {
					m.CacheUser(u.ID, u.DisplayName(), u.Login)
					m.userLoginLoaded[id] = true
				} else {
					m.userMissing[id] = true
				}
			}
		})
	}()
}

// EnsureUserIDs 异步补拉仍不在缓存中的用户 ID，解析姓名与登录名。
func (m *Model) EnsureUserIDs(ids []int) {
	c := m.client
	if c == nil || len(ids) == 0 {
		return
	}
	m.ensureUserMaps()
	var missing []int
	seen := make(map[int]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if m.Users[id] != "" || m.userLoading[id] || m.userMissing[id] {
			continue
		}
		m.userLoading[id] = true
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return
	}
	ctx := m.ctx
	post := m.post
	go func() {
		found := c.UsersByIDs(ctx, missing)
		post(func() {
			if m.client != c {
				return
			}
			m.ensureUserMaps()
			for _, id := range missing {
				delete(m.userLoading, id)
				if u, ok := found[id]; ok {
					m.CacheUser(u.ID, u.DisplayName(), u.Login)
				} else {
					m.userMissing[id] = true
				}
			}
		})
	}()
}

func (m *Model) TrackerFieldKey(projectID, trackerID int) string {
	return strconv.Itoa(projectID) + ":" + strconv.Itoa(trackerID)
}

func (m *Model) LoadTrackerFields(projectID, trackerID int) {
	m.LoadTrackerSchema(projectID, trackerID, 0)
}

func (m *Model) LoadTrackerSchema(projectID, trackerID, preferredStatusID int) {
	if projectID <= 0 || trackerID <= 0 || m.client == nil {
		return
	}
	if m.TrackerFields == nil {
		m.TrackerFields = make(map[string][]r.Ref)
	}
	if m.TrackerSchemas == nil {
		m.TrackerSchemas = make(map[string]r.IssuePageMeta)
	}
	baseKey := m.TrackerFieldKey(projectID, trackerID)
	exactKey := m.trackerSchemaKey(projectID, trackerID, preferredStatusID)
	if _, ok := m.TrackerFields[baseKey]; ok {
		if preferredStatusID <= 0 {
			if _, okS := m.TrackerSchemas[baseKey]; okS {
				return
			}
		} else if _, okS := m.TrackerSchemas[exactKey]; okS {
			return
		}
	}
	if m.trackerLoading == exactKey {
		return
	}
	m.trackerLoading = exactKey
	c := m.client
	ctx, seq := m.trackerOpt.begin(m.ctx)
	post := m.post
	go func() {
		meta, fields := c.TrackerFormMeta(ctx, projectID, trackerID, preferredStatusID)
		post(func() {
			if m.trackerOpt.seq != seq || m.client != c {
				return
			}
			m.trackerLoading = ""
			if m.TrackerFields == nil {
				m.TrackerFields = make(map[string][]r.Ref)
			}
			if m.TrackerSchemas == nil {
				m.TrackerSchemas = make(map[string]r.IssuePageMeta)
			}
			if len(fields) > 0 {
				m.TrackerFields[baseKey] = fields
			}
			if len(meta.CustomFields) > 0 {
				m.MergeCustomFieldDefs(meta.CustomFields)
			}
			if len(meta.CustomFields) > 0 || len(meta.CoreFields) > 0 || len(meta.AllowedStatuses) > 0 {
				m.TrackerSchemas[exactKey] = meta
				if preferredStatusID > 0 {
					m.TrackerSchemas[baseKey] = meta
				}
				if meta.StatusID > 0 {
					m.TrackerSchemas[m.trackerSchemaKey(projectID, trackerID, meta.StatusID)] = meta
				}
				if m.fetchedMetaTrackers == nil {
					m.fetchedMetaTrackers = make(map[string]bool)
				}
				m.fetchedMetaTrackers[baseKey] = true
			}
			m.SyncNewIssueCustomFields()
			m.SyncEditDraftSchemas()
		})
	}()
}

func (m *Model) MediaClient() *r.Client {
	c, _ := m.client.(*r.Client)
	return c
}
