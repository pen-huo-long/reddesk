// Package ui adapts the RedDesk workbench to the Viva desktop.
package ui

import (
	"context"
	"math"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"reddesk/internal/buildinfo"
	"reddesk/internal/gitlab"
	"reddesk/internal/linkrouter"
	r "reddesk/internal/redmine"
	"reddesk/internal/store"
	"reddesk/internal/ui/theme"
	"reddesk/internal/updater"
	"reddesk/internal/workbench"
)

const (
	titlebarHeight  float32 = 42
	maxWarmReadTabs         = 2
)

type filterOpens struct {
	project, status, tracker, priority, version, category, assignee, author bool
}

type historyCacheKey struct {
	issueID      int
	journalCount int
	updated      string
	showActivity bool
	notes        string
	userVer      int
	valid        bool
}

type cachedJournalRow struct {
	index   int
	noteNum int
	id      int
	hasNote bool
	user    string
	notes   string
	label   string
	text    string
}

type relCacheKey struct {
	issueID     int
	updated     string
	issueRefVer int
	childrenLen int
	relsLen     int
	hasCanvas   bool
	valid       bool
}

type tabViewState struct {
	read                   reading
	tab                    string
	notes                  string
	showActivity           bool
	raw                    bool
	selection              v.TextSelectionState
	headerSelection        v.TextSelectionState
	breadcrumbSelection    v.TextSelectionState
	scrollOffset           map[string]float32
	pendingScroll          float32
	pendingSubTab          string
	hasPending             bool
	openAttachments        map[int]bool
	showDetailAttrs        bool
	showAttachments        bool
	checklistsOpen         bool
	commentComposerOpen    bool
	jumpToComments         int
	scrollToBottom         int
	editScrollToBottom     int
	wikiEditScrollToBottom int
	scrollTopY             float32
	commentsTopY           float32
	commentsOffset         float32
	relInitIssueID         int
	childrenOpen           bool
	relationsOpen          bool
	targetNote             int
	jumpToNote             int
	highlightNote          int
	pinNote                bool
	pinNoteApplied         float32
	pinNoteHasApplied      bool
	noteTopY               float32
	noteOffset             float32
	lastUnifiedScroll      float32
	lastWikiScroll         float32
	contentWidth           float32
	pageHeadings           map[string][]tocHeading
	headingNotes           []int
	headingOffsets         map[int]float32
	headingAnchorIndex     map[string]int
	jumpToHeadingIdx       int
	jumpToHeadingFrames    int
	highlightHeadingIdx    int
	pinHeading             bool
	pinHeadingApplied      float32
	pinHeadingHasApplied   bool
	openCollapses          map[string]bool
	activeScrollTopY       float32
	activeScrollOffset     float32
	enterGen               uint64
	historyKey             historyCacheKey
	historyRows            []cachedJournalRow
	historyLayout          historyLayout
	commentCount           int
	relKey                 relCacheKey
	relChildren            []compactRelItem
	relItems               []compactRelItem
	relLayout              compactRelLayout
	gitlabRelInitID        int
	mrsOpen                bool
	testsOpen              bool
	listFilterInited       bool
	listFilterOpen         bool
	listAddFilterOpen      bool
	listAddFilterSearch    string
	listValuePickField     string
	listValuePickOpen      bool
	listValuePickSearch    string
	listProjectPickOpen    bool
	listProjectPickSearch  string
	listScrollY            map[string]float32
	listPendingY           map[string]float32
	listState              v.ListState
	listVer                uint64
	listLocal              string
	anchorMenuOpen         bool
	anchorMenuAt           gfx.Rect
	anchorMenuFrag         string
}

type windowFocusState struct {
	seq       atomic.Uint64
	active    atomic.Bool
	minimized atomic.Bool
}

func newWindowFocusState() *windowFocusState {
	fs := &windowFocusState{}
	fs.active.Store(true)
	return fs
}

func (fs *windowFocusState) isForeground() bool {
	return fs != nil && fs.active.Load() && !fs.minimized.Load()
}

type model struct {
	*workbench.Model
	focusState            *windowFocusState
	updates               *updates
	restore, auto         bool
	strip                 *tabStrip
	quickJumpCtrl         *quickJumpTrigger
	views                 map[string]*tabViewState
	recentMenu            bool
	allTabsMenu           bool
	focusSearch           bool
	quickJumpOpen         bool
	quickJumpDismissed    bool
	quickJumpText         string
	quickJumpFocusFrames  int
	quickJumpErr          string
	quickJumpAnchorRect   gfx.Rect
	quickJumpPanelRect    gfx.Rect
	quickJumpInputID      gfx.ID
	quickJumpLeaveAt      time.Duration
	lastContentKey        string
	darkMode              bool
	gfxTheme              gfx.Theme
	userMenu              bool
	tabCtxMenu            bool
	tabCtxRect            gfx.Rect
	tabCtxKey             string
	customizeOpen         bool
	addWidgetMenu         bool
	grid                  *dashboardGrid
	selectedTimeDay       string
	searchCat             string
	searchPanel           string
	searchScrollY         map[string]float32
	pendingSearchY        map[string]float32
	presetName            string
	editing               int
	deleting              int
	filterSearch          string
	filterOpens           filterOpens
	issueListVer          uint64
	wikiListVer           uint64
	issueListLocal        string
	wikiListLocal         string
	issueList             v.ListState
	wikiList              v.ListState
	newPreviewState       *tabViewState
	editAssigneeOpen      bool
	editAssigneeSearch    string
	newAssigneeOpen       bool
	newAssigneeSearch     string
	newProjectOpen        bool
	newProjectSearch      string
	newProjectExpanded    map[int]bool
	datePickers           map[string]*datePickerState
	editorStates          map[string]*editorSyncState
	editorHeights         map[string]float32
	editorResizeID        string
	editorResizeStartY    float32
	editorResizeStartH    float32
	editorResizeAuto      bool
	editorResizeLastStep  time.Time
	localBitmapSeq        uint64
	pasteSeq              uint64
	avatarVer             int
	avatarBitmap          gfx.Bitmap
	tableModal            tableModalState
	multiAssigneeModal    multiAssigneeModalState
	msgLastText           string
	msgShownAt            time.Duration
	msgSeq                uint64
	msgShownSeq           uint64
	winState              store.WindowState
	persistWindow         bool
	win                   *app.Window
	winSaveMu             sync.Mutex
	winSaveTimer          *time.Timer
	restoreOriginActive   bool
	restoreOriginTarget   gfx.Point
	restoreOriginAttempts int
	restoreOriginDeadline time.Time
	widgetSettingsID      string
	widgetSettingsOpen    bool
	widgetLists           map[string]*v.ListState
	widgetListVers        map[string]uint64
	mediaCache            *mediaBitmapCache
	warmReadTabs          []string
	glEditLoaded          bool
	glEditURL             string
	glEditToken           string
	glEditTokenDirty      bool
	glEditDefaultProj     string
	glEditAliasesText     string
	glEditPrefixes        string
	glEditAdvancedOpen    bool
	glEditCustomMRURL     string
	glEditCustomTestURL   string
	glEditCustomPipePref  string
	glEditCustomBranchVar string
	glEditCustomProjFilt  string
	glEditMsg             string
	glEditErr             string
	copiedBranch          string
	copiedUntil           time.Time
	listerExportMsg       string
	listerExportUntil     time.Time
	pendingExternalURL    string
	lastSyncedRouterBase  string
	lrLoaded              bool
	lrCfg                 linkrouter.Config
	lrBrowsers            []linkrouter.BrowserOption
	lrSelectedDesktop     string
	lrIsDefault           bool
	lrMsg                 string
	lrErr                 string
	cancelConfirmOpen     bool
	cancelConfirmKind     string
	cancelConfirmIssueID  int
	cancelConfirmTabKey   string
}

type GitLabFixture struct {
	Client *gitlab.Client
	Config gitlab.Config
}

func Run(base, key string, fixture *r.Client, gl ...GitLabFixture) error {
	return RunWithInitialURL(base, key, "", fixture, gl...)
}

func RunWithInitialURL(base, key, initialURL string, fixture *r.Client, gl ...GitLabFixture) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m, appCfg, pageCfg := buildConfig(ctx, base, key, fixture, gl...)
	m.pendingExternalURL = strings.TrimSpace(initialURL)
	if fixture == nil {
		if exe, err := os.Executable(); err == nil && exe != "" {
			go linkrouter.RefreshRouterDesktopIfEnabled(exe)
		}
		if closer, err := linkrouter.Listen(ctx, func(raw string) {
			appCfg.Delivery.Post(func() {
				m.handleExternalURL(raw)
			})
		}); err == nil && closer != nil {
			defer closer.Close()
		}
	}
	return app.RunApplication(func(application *app.Application) error {
		win, err := desktop.OpenWindow(application, appCfg, pageCfg)
		if err != nil {
			return err
		}
		m.win = win
		if m.restoreOriginActive {
			tx := int(math.Round(float64(m.restoreOriginTarget.X)))
			ty := int(math.Round(float64(m.restoreOriginTarget.Y)))
			m.restoreOriginAttempts = 1
			_ = win.SetPosition(tx, ty)
		}
		return nil
	})
}

func config(ctx context.Context, base, key string, fixture *r.Client, gl ...GitLabFixture) app.Config {
	_, appCfg, pageCfg := buildConfig(ctx, base, key, fixture, gl...)
	return desktop.Configure(v.NewPage(pageCfg), appCfg)
}

func buildConfig(ctx context.Context, base, key string, fixture *r.Client, gl ...GitLabFixture) (*model, app.Config, v.PageConfig) {
	delivery := &app.Delivery{}
	wb := workbench.New(ctx, delivery.Post, base, key, fixture)
	if len(gl) > 0 && gl[0].Client != nil {
		wb.SetGitLabFixture(gl[0].Client, gl[0].Config)
	}
	m := &model{
		Model:              wb,
		focusState:         newWindowFocusState(),
		auto:               key != "" || fixture != nil,
		strip:              newTabStrip(),
		quickJumpCtrl:      newQuickJumpTrigger(),
		grid:               newDashboardGrid(),
		views:              make(map[string]*tabViewState),
		searchCat:          "issues",
		searchScrollY:      make(map[string]float32),
		pendingSearchY:     make(map[string]float32),
		datePickers:        make(map[string]*datePickerState),
		editorStates:       make(map[string]*editorSyncState),
		editorHeights:      make(map[string]float32),
		newProjectExpanded: make(map[int]bool),
		widgetLists:        make(map[string]*v.ListState),
		widgetListVers:     make(map[string]uint64),
		mediaCache:         newMediaBitmapCache(maxMediaCacheBytes),
		newPreviewState:    &tabViewState{tab: "详情", scrollOffset: make(map[string]float32), openAttachments: make(map[int]bool), jumpToHeadingIdx: -1, highlightHeadingIdx: -1},
	}
	if base == "" && key == "" && fixture == nil {
		m.restore = true
	}
	m.updates = &updates{
		ctx:  ctx,
		post: delivery.Post,
		beforeInstall: func() {
			m.captureCurrentWindowFrame()
			m.saveWindowState()
			_ = m.SaveTabsForUpdate()
		},
		onAutoRefreshChange: func(d time.Duration) {
			if fixture == nil {
				m.SetAutoRefreshInterval(d)
			}
		},
	}
	if fixture == nil {
		m.SetAutoRefreshInterval(updater.Load().AutoRefreshInterval())
	}
	ws := store.DefaultWindowState()
	if fixture == nil {
		ws = store.LoadWindowState()
		m.persistWindow = true
	}
	m.winState = ws
	if m.persistWindow && ws.HasOrigin && !ws.Maximized {
		m.restoreOriginActive = true
		m.restoreOriginTarget = gfx.Point{X: ws.X, Y: ws.Y}
		m.restoreOriginDeadline = time.Now().Add(800 * time.Millisecond)
	}
	savedDark := updater.Load().DarkMode
	theme.Apply(savedDark)
	m.darkMode = savedDark
	m.gfxTheme = theme.GfxTheme()
	pageCfg := v.PageConfig{View: m.page, Theme: &m.gfxTheme}
	var origin *gfx.Point
	if ws.HasOrigin {
		pt := gfx.Point{X: ws.X, Y: ws.Y}
		origin = &pt
	}
	appCfg := app.Config{
		Title:                 buildinfo.Title,
		Width:                 ws.Width,
		Height:                ws.Height,
		Origin:                origin,
		Maximized:             ws.Maximized,
		MinWidth:              store.MinWindowWidth,
		MinHeight:             store.MinWindowHeight,
		WindowMode:            app.WindowCustomTitlebar,
		TitlebarHeight:        titlebarHeight,
		D3D11LowMemoryUploads: true,
		OnFrameChange: func(frame gfx.Rect) {
			if m.winState.Maximized {
				return
			}
			if m.restoreOriginActive {
				dx := frame.X - m.restoreOriginTarget.X
				if dx < 0 {
					dx = -dx
				}
				dy := frame.Y - m.restoreOriginTarget.Y
				if dy < 0 {
					dy = -dy
				}
				if (dx <= 4 && dy <= 4) || time.Now().After(m.restoreOriginDeadline) {
					m.restoreOriginActive = false
				} else {
					if m.restoreOriginAttempts < 2 && m.win != nil {
						m.restoreOriginAttempts++
						win := m.win
						tx := int(math.Round(float64(m.restoreOriginTarget.X)))
						ty := int(math.Round(float64(m.restoreOriginTarget.Y)))
						time.AfterFunc(60*time.Millisecond, func() {
							_ = win.SetPosition(tx, ty)
						})
					}
					return
				}
			}
			if frame.Width >= store.MinWindowWidth && frame.Height >= store.MinWindowHeight {
				m.winState.HasOrigin = true
				m.winState.X = frame.X
				m.winState.Y = frame.Y
				m.winState.Width = int(frame.Width)
				m.winState.Height = int(frame.Height)
				m.scheduleSaveWindowState()
			}
		},
		OnResize: func(size gfx.Size) {
			if !m.winState.Maximized && size.Width >= store.MinWindowWidth && size.Height >= store.MinWindowHeight {
				m.winState.Width = int(size.Width)
				m.winState.Height = int(size.Height)
				m.scheduleSaveWindowState()
			}
		},
		OnMaximize: func(maximized bool) {
			m.winState.Maximized = maximized
			if maximized {
				m.restoreOriginActive = false
			}
			m.scheduleSaveWindowState()
		},
		OnCloseRequest: func(closeWin func()) {
			m.captureCurrentWindowFrame()
			m.saveWindowState()
			closeWin()
		},
		OnActivate: func() {
			m.focusState.active.Store(true)
			m.SetWindowActive(true)
		},
		OnDeactivate: func() gfx.EventResult {
			m.editorResizeID = ""
			m.editorResizeAuto = false
			m.focusState.active.Store(false)
			m.SetWindowActive(false)
			return gfx.EventResult{}
		},
		OnMinimize: func(minimized bool) {
			m.focusState.minimized.Store(minimized)
			m.SetWindowMinimized(minimized)
		},
		OnClosed: func() {
			m.saveWindowState()
		},
		ClearColor: app.Color{Red: float64(theme.White.Red), Green: float64(theme.White.Green), Blue: float64(theme.White.Blue), Alpha: 1},
		WindowControls: func() app.WindowControlsStyle {
			if theme.Dark {
				return app.WindowControlsStyle{
					Foreground:      gfx.RGB(203, 213, 225),
					Hover:           gfx.RGBA(255, 255, 255, 0.12),
					Pressed:         gfx.RGBA(255, 255, 255, 0.20),
					Close:           gfx.RGB(220, 53, 69),
					CloseForeground: gfx.RGB(255, 255, 255),
				}
			}
			return app.WindowControlsStyle{
				Foreground:      gfx.RGB(51, 65, 85),
				Hover:           gfx.RGBA(15, 23, 42, 0.10),
				Pressed:         gfx.RGBA(15, 23, 42, 0.18),
				Close:           gfx.RGB(220, 53, 69),
				CloseForeground: gfx.RGB(255, 255, 255),
			}
		},
		Delivery: delivery,
	}
	return m, appCfg, pageCfg
}

func (m *model) captureCurrentWindowFrame() {
	if !m.persistWindow || m.win == nil || m.winState.Maximized || m.restoreOriginActive {
		return
	}
	if rect, ok := m.win.Frame(); ok && rect.Width >= store.MinWindowWidth && rect.Height >= store.MinWindowHeight {
		m.winState.HasOrigin = true
		m.winState.X = rect.X
		m.winState.Y = rect.Y
		m.winState.Width = int(rect.Width)
		m.winState.Height = int(rect.Height)
	}
}

func (m *model) scheduleSaveWindowState() {
	if !m.persistWindow {
		return
	}
	snap := m.winState
	m.winSaveMu.Lock()
	if m.winSaveTimer != nil {
		m.winSaveTimer.Stop()
	}
	m.winSaveTimer = time.AfterFunc(400*time.Millisecond, func() {
		_ = store.SaveWindowState(snap)
	})
	m.winSaveMu.Unlock()
}

func (m *model) saveWindowState() {
	if !m.persistWindow {
		return
	}
	m.winSaveMu.Lock()
	if m.winSaveTimer != nil {
		m.winSaveTimer.Stop()
		m.winSaveTimer = nil
	}
	m.winSaveMu.Unlock()
	_ = store.SaveWindowState(m.winState)
}

func (m *model) setDarkMode(dark, save bool) {
	m.darkMode = dark
	theme.Apply(dark)
	m.gfxTheme = theme.GfxTheme()
	if save && m.updates != nil {
		m.updates.settings.DarkMode = dark
		m.updates.save()
	}
}

func (m *model) viewState(key string) *tabViewState {
	st := m.views[key]
	if st == nil {
		st = &tabViewState{
			tab:                 "详情",
			scrollOffset:        make(map[string]float32),
			openAttachments:     make(map[int]bool),
			headingOffsets:      make(map[int]float32),
			headingAnchorIndex:  make(map[string]int),
			openCollapses:       make(map[string]bool),
			jumpToHeadingIdx:    -1,
			highlightHeadingIdx: -1,
		}
		m.views[key] = st
	} else {
		if st.scrollOffset == nil {
			st.scrollOffset = make(map[string]float32)
		}
		if st.openAttachments == nil {
			st.openAttachments = make(map[int]bool)
		}
		if st.headingOffsets == nil {
			st.headingOffsets = make(map[int]float32)
		}
		if st.headingAnchorIndex == nil {
			st.headingAnchorIndex = make(map[string]int)
		}
		if st.openCollapses == nil {
			st.openCollapses = make(map[string]bool)
		}
	}
	return st
}

func (m *model) releaseTabHeavyState(st *tabViewState) {
	if st == nil {
		return
	}
	// Drafts live in workbench. Drop the entire field (including undo history)
	// when its owning view is closed or evicted.
	for id, editor := range m.editorStates {
		if editor.owner == st {
			delete(m.editorStates, id)
		}
	}
	if st.read.cancel != nil {
		st.read.cancel()
	}
	st.read = reading{}
	st.historyRows = nil
	st.pageHeadings = nil
	st.headingNotes = nil
	st.historyLayout = historyLayout{}
	st.historyKey = historyCacheKey{}
	st.relChildren = nil
	st.relItems = nil
	st.relKey = relCacheKey{}
}

func (m *model) touchWarmReadTab(key string) {
	if key == "" || key == workbench.DashboardKey || key == workbench.SearchKey {
		return
	}
	found := false
	for i, k := range m.warmReadTabs {
		if k == key {
			copy(m.warmReadTabs[i:], m.warmReadTabs[i+1:])
			m.warmReadTabs[len(m.warmReadTabs)-1] = key
			found = true
			break
		}
	}
	if !found {
		m.warmReadTabs = append(m.warmReadTabs, key)
	}
	for len(m.warmReadTabs) > maxWarmReadTabs {
		evictKey := m.warmReadTabs[0]
		m.warmReadTabs = m.warmReadTabs[1:]
		if st := m.views[evictKey]; st != nil {
			m.releaseTabHeavyState(st)
		}
	}
}

func (m *model) pruneViews() {
	alive := make(map[string]bool, len(m.Tabs))
	for _, t := range m.Tabs {
		alive[t.Key] = true
	}
	for k := range m.views {
		if !alive[k] {
			m.releaseTabHeavyState(m.views[k])
			delete(m.views, k)
		}
	}
	if len(m.warmReadTabs) > 0 {
		kept := m.warmReadTabs[:0]
		for _, k := range m.warmReadTabs {
			if alive[k] {
				kept = append(kept, k)
			}
		}
		m.warmReadTabs = kept
	}
}

func (m *model) closeTab(key string, force bool) {
	if m.CloseTab(key, force) {
		m.pruneViews()
	}
}

func (m *model) save(items []store.Preset) {
	if m.Save(items) {
		m.presetName = ""
		m.editing, m.deleting = 0, 0
	}
}
