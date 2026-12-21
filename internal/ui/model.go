// Package ui adapts the RedDesk workbench to the Viva desktop.
package ui

import (
	"context"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"reddesk/internal/buildinfo"
	r "reddesk/internal/redmine"
	"reddesk/internal/store"
	"reddesk/internal/ui/theme"
	"reddesk/internal/updater"
	"reddesk/internal/workbench"
)

const titlebarHeight float32 = 42

type filterOpens struct {
	project, status, tracker, priority, version, category, assignee, author bool
}

type tabViewState struct {
	read                 reading
	tab                  string
	notes                string
	showActivity         bool
	raw                  bool
	selection            v.TextSelectionState
	headerSelection      v.TextSelectionState
	scrollOffset         map[string]float32
	pendingScroll        float32
	pendingSubTab        string
	hasPending           bool
	openAttachments      map[int]bool
	showDetailAttrs      bool
	showAttachments      bool
	checklistsOpen       bool
	commentComposerOpen  bool
	jumpToComments       int
	scrollToBottom       int
	scrollTopY           float32
	commentsTopY         float32
	commentsOffset       float32
	relInitIssueID       int
	childrenOpen         bool
	relationsOpen        bool
	targetNote           int
	jumpToNote           int
	highlightNote        int
	pinNote              bool
	pinNoteApplied       float32
	pinNoteHasApplied    bool
	noteTopY             float32
	noteOffset           float32
	lastUnifiedScroll    float32
	lastWikiScroll       float32
	contentWidth         float32
	headingOffsets       map[int]float32
	headingAnchorIndex   map[string]int
	jumpToHeadingIdx     int
	jumpToHeadingFrames  int
	highlightHeadingIdx  int
	pinHeading           bool
	pinHeadingApplied    float32
	pinHeadingHasApplied bool
	openCollapses        map[string]bool
	activeScrollTopY     float32
	activeScrollOffset   float32
}

type model struct {
	*workbench.Model
	updates              *updates
	restore, auto        bool
	strip                *tabStrip
	views                map[string]*tabViewState
	recentMenu           bool
	allTabsMenu          bool
	focusSearch          bool
	quickJumpOpen        bool
	quickJumpDismissed   bool
	quickJumpText        string
	quickJumpFocusFrames int
	quickJumpErr         string
	quickJumpAnchorRect  gfx.Rect
	quickJumpPanelRect   gfx.Rect
	quickJumpInputID     gfx.ID
	quickJumpLeaveAt     time.Duration
	lastContentKey       string
	darkMode             bool
	gfxTheme             gfx.Theme
	userMenu             bool
	tabCtxMenu           bool
	tabCtxRect           gfx.Rect
	tabCtxKey            string
	customizeOpen        bool
	addWidgetMenu        bool
	grid                 *dashboardGrid
	selectedTimeDay      string
	searchCat            string
	searchPanel          string
	searchScrollY        map[string]float32
	pendingSearchY       map[string]float32
	presetName           string
	editing              int
	deleting             int
	filterSearch         string
	filterOpens          filterOpens
	issueListVer         uint64
	wikiListVer          uint64
	issueList            v.ListState
	wikiList             v.ListState
	newPreviewState      *tabViewState
	editAssigneeOpen     bool
	editAssigneeSearch   string
	newAssigneeOpen      bool
	newAssigneeSearch    string
	newProjectOpen       bool
	newProjectSearch     string
	newProjectExpanded   map[int]bool
	datePickers          map[string]*datePickerState
	editorStates         map[string]*editorSyncState
	editorHeights        map[string]float32
	editorResizeID       string
	editorResizeStartY   float32
	editorResizeStartH   float32
	localBitmapSeq       uint64
	pasteSeq             uint64
	avatarVer            int
	avatarBitmap         gfx.Bitmap
	tableModal           tableModalState
	multiAssigneeModal   multiAssigneeModalState
	msgLastText          string
	msgShownAt           time.Duration
	msgShownPage         string
	winState             store.WindowState
	persistWindow        bool
	widgetSettingsID     string
	widgetSettingsOpen   bool
}

func Run(base, key string, fixture *r.Client) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var canvas gfx.Canvas
	return app.RunCanvas(config(ctx, base, key, fixture), &canvas)
}

func config(ctx context.Context, base, key string, fixture *r.Client) app.Config {
	delivery := &app.Delivery{}
	m := &model{
		Model:              workbench.New(ctx, delivery.Post, base, key, fixture),
		auto:               key != "" || fixture != nil,
		strip:              newTabStrip(),
		grid:               newDashboardGrid(),
		views:              make(map[string]*tabViewState),
		searchCat:          "issues",
		searchScrollY:      make(map[string]float32),
		pendingSearchY:     make(map[string]float32),
		datePickers:        make(map[string]*datePickerState),
		editorStates:       make(map[string]*editorSyncState),
		editorHeights:      make(map[string]float32),
		newProjectExpanded: make(map[int]bool),
		newPreviewState:    &tabViewState{tab: "详情", scrollOffset: make(map[string]float32), openAttachments: make(map[int]bool), jumpToHeadingIdx: -1, highlightHeadingIdx: -1},
	}
	if base == "" && key == "" && fixture == nil {
		m.restore = true
	}
	m.updates = &updates{
		ctx:  ctx,
		post: delivery.Post,
		beforeInstall: func() {
			m.saveWindowState()
			_ = m.SaveTabsForUpdate()
		},
	}
	ws := store.DefaultWindowState()
	if fixture == nil {
		ws = store.LoadWindowState()
		m.persistWindow = true
	}
	m.winState = ws
	savedDark := updater.Load().DarkMode
	theme.Apply(savedDark)
	m.darkMode = savedDark
	m.gfxTheme = theme.GfxTheme()
	page := v.NewPage(v.PageConfig{View: m.page, Theme: &m.gfxTheme})
	var origin *gfx.Point
	if ws.HasOrigin {
		pt := gfx.Point{X: ws.X, Y: ws.Y}
		origin = &pt
	}
	return desktop.Configure(page, app.Config{
		Title:          buildinfo.Title,
		Width:          ws.Width,
		Height:         ws.Height,
		Origin:         origin,
		Maximized:      ws.Maximized,
		MinWidth:       store.MinWindowWidth,
		MinHeight:      store.MinWindowHeight,
		WindowMode:     app.WindowCustomTitlebar,
		TitlebarHeight: titlebarHeight,
		OnFrameChange: func(frame gfx.Rect) {
			if !m.winState.Maximized && frame.Width >= store.MinWindowWidth && frame.Height >= store.MinWindowHeight {
				m.winState.HasOrigin = true
				m.winState.X = frame.X
				m.winState.Y = frame.Y
				m.winState.Width = int(frame.Width)
				m.winState.Height = int(frame.Height)
			}
		},
		OnResize: func(size gfx.Size) {
			if !m.winState.Maximized && size.Width >= store.MinWindowWidth && size.Height >= store.MinWindowHeight {
				m.winState.Width = int(size.Width)
				m.winState.Height = int(size.Height)
			}
		},
		OnMaximize: func(maximized bool) {
			m.winState.Maximized = maximized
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
	})
}

func (m *model) saveWindowState() {
	if !m.persistWindow {
		return
	}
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

func (m *model) pruneViews() {
	alive := make(map[string]bool, len(m.Tabs))
	for _, t := range m.Tabs {
		alive[t.Key] = true
	}
	for k := range m.views {
		if !alive[k] {
			delete(m.views, k)
		}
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
