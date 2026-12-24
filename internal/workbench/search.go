package workbench

import (
	"errors"
	"strconv"
	"strings"

	r "reddesk/internal/redmine"
)

type SearchBucket struct {
	task
	Rows          []r.Row
	filtered      []r.Row
	matches       []int
	allMatched    bool
	index         []string
	seen          map[string]struct{}
	filteredTerm  string
	Total, Offset int
	More, Busy    bool
	Err           string
	ListVersion   uint64
}

func (b *SearchBucket) reset() {
	b.Rows = nil
	b.filtered = nil
	b.matches = nil
	b.allMatched = false
	b.index = nil
	b.seen = nil
	b.filteredTerm = ""
	b.Total = 0
	b.Offset = 0
	b.More = false
	b.Err = ""
	b.ListVersion++
}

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

// RunSearch queries the requested issue and Wiki buckets.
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
		// Normalize each incoming page off the window thread.
		index := make([]string, len(p.Rows))
		for i, row := range p.Rows {
			index[i] = searchText(row)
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
			b.appendPage(p.Rows, index)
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
