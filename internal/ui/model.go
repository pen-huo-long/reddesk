// Package ui owns all mutable window state. Workers only return immutable results.
package ui

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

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
}

type model struct {
	post                       func(func()) bool
	ctx                        context.Context
	connect, search, detail    task
	base, key, username, err   string
	auto, connecting, narrowed bool
	editing, deleting          int
	client                     reader
	catalog                    r.Catalog
	catalogDone                bool
	file                       store.File
	presets                    []store.Preset
	message, presetName        string
	query, applied             r.Query
	rows                       []r.Row
	filtered                   []r.Row
	filteredCount              int
	filteredTerm               string
	total, offset              int
	more, busy                 bool
	searchErr                  string
	selected                   string
	issue                      r.Issue
	wiki                       r.Wiki
	loading                    bool
	detailErr                  string
	split                      v.SplitterState
	list                       v.ListState
	selection                  v.TextSelectionState
	panel, tab, local, notes   string
	focus                      bool
}

func Run(base, key string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	delivery := &app.Delivery{}
	m := &model{post: delivery.Post, ctx: ctx, base: base, key: key, auto: key != ""}
	theme := gfx.LightTheme()
	page := v.NewPage(v.PageConfig{View: m.page, Theme: &theme})
	cfg := desktop.Configure(page, app.Config{Title: "RedDesk", Width: 1280, Height: 850, MinWidth: 960, MinHeight: 640, Delivery: delivery})
	var canvas gfx.Canvas
	return app.RunCanvas(cfg, &canvas)
}

func (m *model) disconnect(msg string) {
	m.connect.stop()
	m.search.stop()
	m.detail.stop()
	// Keep generation counters so even a late result for the same account is rejected.
	*m = model{ctx: m.ctx, post: m.post, base: m.base, err: msg, connect: m.connect, search: m.search, detail: m.detail}
}

func (m *model) login() {
	if m.connecting {
		return
	}
	c, e := r.New(m.base, m.key)
	if e != nil {
		m.err = e.Error()
		return
	}
	m.key = ""
	m.err = ""
	m.connecting = true
	ctx, seq := m.connect.begin(m.ctx)
	post := m.post
	go func() {
		u, err := c.Me(ctx)
		post(func() {
			if m.connect.seq != seq {
				return
			}
			m.connecting = false
			if err != nil {
				m.err = err.Error()
				return
			}
			m.client = c
			m.username = strings.TrimSpace(u.Lastname + u.Firstname)
			if m.username == "" {
				m.username = u.Login
			}
			var loadErr error
			m.file, loadErr = store.Account(c.Base(), u.ID)
			if loadErr == nil {
				m.presets, loadErr = m.file.Load()
			}
			if loadErr != nil {
				m.file = ""
				m.message = "预设读取失败，已暂停写入"
			}
			m.split.Pos = 370
			m.query = r.Query{Mine: true, Status: -1}
			m.run(false)
		})
		if err != nil {
			return
		}
		catalog := c.Catalog(ctx)
		post(func() {
			if m.connect.seq == seq && m.client == c {
				m.catalog = catalog
				m.catalogDone = true
			}
		})
	}()
}

func (m *model) run(next bool) {
	c, q := m.client, m.query
	if c == nil {
		return
	}
	ctx, seq := m.search.begin(m.ctx)
	post := m.post
	off := 0
	if next {
		off = m.offset
		q = m.applied
	} else {
		m.applied = q
		m.rows = nil
		m.filtered = nil
		m.filteredCount = 0
		m.list = v.ListState{}
		m.list.ScrollTo(0, v.ListStart)
		m.total = 0
		m.offset = 0
		m.more = false
		m.local = ""
		m.clearDetail()
	}
	m.busy = true
	m.searchErr = ""
	go func() {
		// Page through sparse full-text hits, without launching an unbounded scan.
		p, err := c.Search(ctx, q, off)
		for tries := 1; err == nil && len(p.Rows) == 0 && p.More && tries < 3; tries++ {
			p, err = c.Search(ctx, q, p.Next)
		}
		post(func() {
			if seq != m.search.seq {
				return
			}
			m.busy = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.disconnect(err.Error())
					return
				}
				if errors.Is(err, r.Status(403)) {
					m.rows = nil
					m.filtered = nil
					m.filteredCount = 0
					m.clearDetail()
					m.more = false
				}
				m.searchErr = err.Error()
				return
			}
			seen := make(map[string]bool, len(m.rows))
			for _, x := range m.rows {
				seen[x.Key()] = true
			}
			for _, x := range p.Rows {
				if !seen[x.Key()] {
					m.rows = append(m.rows, x)
					seen[x.Key()] = true
				}
			}
			m.total = p.Total
			m.offset = p.Next
			m.more = p.More
		})
	}()
}

func (m *model) clearDetail() {
	m.detail.stop()
	m.selected = ""
	m.issue = r.Issue{}
	m.wiki = r.Wiki{}
	m.loading = false
	m.detailErr = ""
	m.tab = "详情"
	m.notes = ""
	m.selection = v.TextSelectionState{}
}

func (m *model) selectRow(row r.Row) {
	if row.Key() == m.selected {
		return
	}
	m.clearDetail()
	m.selected = row.Key()
	m.loading = true
	c := m.client
	ctx, seq := m.detail.begin(m.ctx)
	post := m.post
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(140 * time.Millisecond):
		}
		var issue r.Issue
		var wiki r.Wiki
		var err error
		if row.Wiki != "" {
			wiki, err = c.Wiki(ctx, row)
		} else {
			issue, err = c.Issue(ctx, row.ID)
		}
		post(func() {
			if seq != m.detail.seq {
				return
			}
			m.loading = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.disconnect(err.Error())
					return
				}
				if errors.Is(err, r.Status(403)) || errors.Is(err, r.Status(404)) {
					for i, x := range m.rows {
						if x.Key() == row.Key() {
							m.rows = append(m.rows[:i], m.rows[i+1:]...)
							m.filtered = nil
							m.filteredCount = 0
							break
						}
					}
					m.list = v.ListState{}
					m.message = "已移除不可访问的工单或页面"
				}
				m.detailErr = err.Error()
				return
			}
			m.issue = issue
			m.wiki = wiki
		})
	}()
}

func (m *model) save(items []store.Preset) {
	if m.file == "" || m.file.Save(items) != nil {
		m.message = "无法保存预设，请检查配置目录"
		return
	}
	m.presets = items
	m.message = "预设已保存"
	m.presetName = ""
	m.editing, m.deleting = 0, 0
}

// Cache the loaded-page filter so rendering a frame does not rescan the Wiki index.
func (m *model) filteredRows() []r.Row {
	if m.local == "" {
		return m.rows
	}
	if m.filteredTerm == m.local && m.filteredCount == len(m.rows) {
		return m.filtered
	}
	m.filteredTerm = m.local
	m.filteredCount = len(m.rows)
	m.filtered = nil
	term := strings.ToLower(strings.TrimSpace(m.local))
	for _, x := range m.rows {
		text := strings.Join([]string{x.Title, x.Owner, x.State, x.Project, x.Kind}, " ")
		if x.ID != 0 {
			text += " #" + strconv.Itoa(x.ID)
		}
		if strings.Contains(strings.ToLower(text), term) {
			m.filtered = append(m.filtered, x)
		}
	}
	return m.filtered
}
