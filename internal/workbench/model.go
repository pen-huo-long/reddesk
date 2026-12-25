// Package workbench manages session, tabs, workspace widgets, and search state independently of the UI.
package workbench

import (
	"context"
	"errors"
	"strings"
	"time"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
	"reddesk/internal/store"
)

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
	IssueListMetas                  map[string]r.IssueListMeta
	issueListMetaLoading            map[string]bool
	issueListMetaTasks              map[string]*task
	filterValLoading                map[string]bool
	listTabSeq                      uint64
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

type postFunc = func(func()) bool

func New(ctx context.Context, post func(func()) bool, base, key string, fixture *r.Client) *Model {
	return &Model{
		ctx:                  ctx,
		post:                 post,
		Base:                 base,
		Key:                  key,
		fixture:              fixture,
		WidgetStates:         make(map[string]*WidgetData),
		SearchSnapshots:      make(map[string]SearchSnapshot),
		CommentDrafts:        make(map[int]*CommentDraft),
		EditDrafts:           make(map[int]*IssueEditDraft),
		WikiDrafts:           make(map[string]*WikiEditDraft),
		TimeDrafts:           make(map[int]*TimeEntryDraft),
		TrackerFields:        make(map[string][]r.Ref),
		TrackerSchemas:       make(map[string]r.IssuePageMeta),
		IssueSchemas:         make(map[int]r.IssuePageMeta),
		IssueRefs:            make(map[int]r.IssueBrief),
		issueRefMissing:      make(map[int]bool),
		issueRefLoading:      make(map[int]bool),
		issueRefPending:      make(map[int]bool),
		Users:                make(map[int]string),
		UserLogins:           make(map[string]string),
		loadedProjUsers:      make(map[int]bool),
		userLoading:          make(map[int]bool),
		userMissing:          make(map[int]bool),
		userLoginLoaded:      make(map[int]bool),
		ProjectAllVersions:   make(map[int]map[int]string),
		ProjectCategories:    make(map[int]map[int]string),
		fetchedMetaTrackers:  make(map[string]bool),
		fetchedMetaIssues:    make(map[int]bool),
		IssueListMetas:       make(map[string]r.IssueListMeta),
		issueListMetaLoading: make(map[string]bool),
		issueListMetaTasks:   make(map[string]*task),
		filterValLoading:     make(map[string]bool),
		checklistBusy:        make(map[int]bool),
		RelationDrafts:       make(map[int]*RelationDraft),
		gitlabListerCache:    make(map[int]*GitLabListerCache),
		windowActive:         true,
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
		tab.stopTasks()
	}
	for _, ws := range m.WidgetStates {
		ws.task.stop()
	}
	for _, mt := range m.issueListMetaTasks {
		mt.stop()
	}
	// Keep generation counters so even a late result for the same account is rejected.
	*m = Model{
		ctx:                  m.ctx,
		post:                 m.post,
		Base:                 m.Base,
		Err:                  msg,
		fixture:              m.fixture,
		gitlabFixture:        m.gitlabFixture,
		gitlabFixtureCfg:     m.gitlabFixtureCfg,
		connect:              m.connect,
		projectOpt:           m.projectOpt,
		trackerOpt:           m.trackerOpt,
		timeEditLookup:       m.timeEditLookup,
		gitlabTestTask:       m.gitlabTestTask,
		gitlabListerTask:     m.gitlabListerTask,
		WidgetStates:         make(map[string]*WidgetData),
		SearchSnapshots:      make(map[string]SearchSnapshot),
		CommentDrafts:        make(map[int]*CommentDraft),
		EditDrafts:           make(map[int]*IssueEditDraft),
		WikiDrafts:           make(map[string]*WikiEditDraft),
		TimeDrafts:           make(map[int]*TimeEntryDraft),
		TrackerFields:        make(map[string][]r.Ref),
		TrackerSchemas:       make(map[string]r.IssuePageMeta),
		IssueSchemas:         make(map[int]r.IssuePageMeta),
		IssueRefs:            make(map[int]r.IssueBrief),
		issueRefMissing:      make(map[int]bool),
		issueRefLoading:      make(map[int]bool),
		issueRefPending:      make(map[int]bool),
		Users:                make(map[int]string),
		UserLogins:           make(map[string]string),
		loadedProjUsers:      make(map[int]bool),
		userLoading:          make(map[int]bool),
		userMissing:          make(map[int]bool),
		userLoginLoaded:      make(map[int]bool),
		ProjectAllVersions:   make(map[int]map[int]string),
		ProjectCategories:    make(map[int]map[int]string),
		fetchedMetaTrackers:  make(map[string]bool),
		fetchedMetaIssues:    make(map[int]bool),
		IssueListMetas:       make(map[string]r.IssueListMeta),
		issueListMetaLoading: make(map[string]bool),
		issueListMetaTasks:   make(map[string]*task),
		filterValLoading:     make(map[string]bool),
		checklistBusy:        make(map[int]bool),
		RelationDrafts:       make(map[int]*RelationDraft),
		gitlabListerCache:    make(map[int]*GitLabListerCache),
		autoRefreshInterval:  m.autoRefreshInterval,
		windowActive:         m.windowActive,
		windowMinimized:      m.windowMinimized,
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
		case TabIssueList:
			spec := t.ListSpec.Clone()
			st.Kind = "issue_list"
			st.ListSpec = &spec
			st.ListSourceURL = t.ListSourceURL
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
		case "issue_list":
			if st.ListSpec != nil {
				t := m.OpenIssueList(*st.ListSpec, st.ListSourceURL, false)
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

func (m *Model) MediaClient() *r.Client {
	c, _ := m.client.(*r.Client)
	return c
}
