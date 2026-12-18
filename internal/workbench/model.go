// Package workbench manages session, query and detail state independently of the UI.
package workbench

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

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
}

// Model belongs to the window thread. Only post delivers worker results.
type Model struct {
	post                                postFunc
	ctx                                 context.Context
	connect, search, detail, projectOpt task
	fixture                             *r.Client
	client                              reader
	Base, Key, Username, Err            string
	Connecting, Remember                bool
	saved                               bool
	DetailContext                       context.Context
	Catalog                             r.Catalog
	CatalogDone                         bool
	ProjectCatalog                      r.ProjectCatalog
	ProjectCatalogID                    int
	file                                store.File
	Presets                             []store.Preset
	Message                             string
	Query, Applied                      r.Query
	Rows                                []r.Row
	filtered                            []r.Row
	filteredCount                       int
	filteredTerm                        string
	Total, Offset                       int
	More, Busy                          bool
	SearchErr                           string
	Selected                            string
	SelectedRow                         r.Row
	Issue                               r.Issue
	Wiki                                r.Wiki
	Loading                             bool
	DetailErr, Local                    string
	ListVersion                         uint64
}

type postFunc = func(func()) bool

func New(ctx context.Context, post func(func()) bool, base, key string, fixture *r.Client) *Model {
	return &Model{ctx: ctx, post: post, Base: base, Key: key, fixture: fixture}
}

func (m *Model) Connected() bool { return m.client != nil }
func (m *Model) Mock() bool      { return m.fixture != nil }

func (m *Model) Disconnect(msg string) {
	m.connect.stop()
	m.search.stop()
	m.detail.stop()
	m.projectOpt.stop()
	// Keep generation counters so even a late result for the same account is rejected.
	*m = Model{ctx: m.ctx, post: m.post, Base: m.Base, Err: msg, fixture: m.fixture,
		connect: m.connect, search: m.search, detail: m.detail, projectOpt: m.projectOpt, ListVersion: m.ListVersion + 1}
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
			m.Username = strings.TrimSpace(u.Lastname + u.Firstname)
			if m.Username == "" {
				m.Username = u.Login
			}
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

			m.Query = r.Query{}
			m.Run(false)
		})
		if err != nil {
			return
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

func (m *Model) Run(next bool) {
	c := m.client
	if c == nil {
		return
	}
	ctx, seq := m.search.begin(m.ctx)
	post := m.post
	off := 0
	var q r.Query
	if next {
		off = m.Offset
		q = m.Applied.Clone()
	} else {
		q = m.Query.Clone()
		m.resetResults(q)
	}
	effective := q
	if effective.IsDefaultTodo() {
		effective = r.TodoQuery()
	}
	m.Busy = true
	m.SearchErr = ""
	go func() {
		// Page through sparse full-text hits, without launching an unbounded scan.
		p, err := c.Search(ctx, effective, off)
		for tries := 1; err == nil && len(p.Rows) == 0 && p.More && tries < 3; tries++ {
			p, err = c.Search(ctx, effective, p.Next)
		}
		post(func() {
			if seq != m.search.seq {
				return
			}
			m.Busy = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				if errors.Is(err, r.Status(403)) {
					m.Rows = nil
					m.filtered = nil
					m.filteredCount = 0
					m.ClearDetail()
					m.More = false
				}
				m.SearchErr = err.Error()
				return
			}
			seen := make(map[string]bool, len(m.Rows))
			for _, x := range m.Rows {
				seen[x.Key()] = true
			}
			for _, x := range p.Rows {
				if !seen[x.Key()] {
					m.Rows = append(m.Rows, x)
					seen[x.Key()] = true
				}
			}
			m.Total = p.Total
			m.Offset = p.Next
			m.More = p.More
		})
	}()
}

func (m *Model) ClearDetail() {
	m.detail.stop()
	m.DetailContext = nil
	m.Selected = ""
	m.SelectedRow = r.Row{}
	m.Issue = r.Issue{}
	m.Wiki = r.Wiki{}
	m.Loading = false
	m.DetailErr = ""
}

func (m *Model) SelectRow(row r.Row) {
	if row.Key() == m.Selected {
		return
	}
	m.ClearDetail()
	m.Selected = row.Key()
	m.SelectedRow = row
	m.Loading = true
	c := m.client
	ctx, seq := m.detail.begin(m.ctx)
	m.DetailContext = ctx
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
			m.Loading = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				if errors.Is(err, r.Status(403)) || errors.Is(err, r.Status(404)) {
					for i, x := range m.Rows {
						if x.Key() == row.Key() {
							m.Rows = append(m.Rows[:i], m.Rows[i+1:]...)
							m.filtered = nil
							m.filteredCount = 0
							break
						}
					}
					m.ListVersion++
					m.Message = "已移除不可访问的工单或页面"
				}
				m.DetailErr = err.Error()
				return
			}
			m.Issue = issue
			m.Wiki = wiki
		})
	}()
}

func (m *Model) Save(items []store.Preset) bool {
	if m.file == "" || m.file.Save(items) != nil {
		m.Message = "无法保存预设，请检查配置目录"
		return false
	}
	m.Presets = items
	m.Message = "预设已保存"
	return true
}

// Cache the loaded-page filter so rendering a frame does not rescan the Wiki index.
func (m *Model) FilteredRows() []r.Row {
	if m.Local == "" {
		return m.Rows
	}
	if m.filteredTerm == m.Local && m.filteredCount == len(m.Rows) {
		return m.filtered
	}
	m.filteredTerm = m.Local
	m.filteredCount = len(m.Rows)
	m.filtered = nil
	term := strings.ToLower(strings.TrimSpace(m.Local))
	for _, x := range m.Rows {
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

func (m *Model) resetResults(q r.Query) {
	m.Applied = q.Clone()
	m.Rows = nil
	m.filtered = nil
	m.filteredCount = 0
	m.ListVersion++

	m.Total = 0
	m.Offset = 0
	m.More = false
	m.Local = ""
	m.ClearDetail()
	m.SearchErr = ""
}

func (m *Model) PrepareWiki() {
	m.search.stop()
	m.Busy = false
	m.resetResults(m.Query)
}

func (m *Model) ShowingTodo() bool {
	return m.Applied.IsDefaultTodo()
}

func (m *Model) WebURL() string {
	if c := m.MediaClient(); c != nil {
		return c.WebURL(m.SelectedRow)
	}
	return ""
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
		})
	}()
}

func (m *Model) MediaClient() *r.Client {
	c, _ := m.client.(*r.Client)
	return c
}
