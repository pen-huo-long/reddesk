package workbench

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	r "reddesk/internal/redmine"
)

const issueListPageSize = 50

// OpenIssueList 在独立列表标签页中打开指定查询条件。
// 若 sourceURL 非空且已存在语义相同的列表页，则直接激活该标签页避免重复开页。
func (m *Model) OpenIssueList(spec r.IssueListSpec, sourceURL string, afterActive bool) *Tab {
	norm := spec.Clone()
	if len(norm.Filters) == 0 && norm.QueryID == 0 && len(norm.ExtraParams) == 0 {
		norm.Filters = r.DefaultIssueListSpec(norm.ProjectSlug).Filters
	}
	sourceURL = strings.TrimSpace(sourceURL)
	if sourceURL != "" {
		for _, t := range m.Tabs {
			if t.Kind == TabIssueList && t.ListSpec.Equal(norm) {
				if t.ListSourceURL == "" {
					t.ListSourceURL = sourceURL
				}
				m.ActivateTab(t.Key)
				return t
			}
		}
	}
	m.listTabSeq++
	key := fmt.Sprintf("list:%d", m.listTabSeq)
	t := &Tab{
		Key:           key,
		Kind:          TabIssueList,
		Title:         m.IssueListTitle(norm),
		ListSpec:      norm.Clone(),
		ListDraft:     norm.Clone(),
		ListSourceURL: sourceURL,
	}
	m.insertTab(t, afterActive)
	m.EnsureIssueListMeta(norm.ProjectSlug)
	m.LoadIssueList(t.Key, false)
	return t
}

// OpenDefaultIssueList 打开或激活默认的全局问题列表标签页。
func (m *Model) OpenDefaultIssueList() *Tab {
	def := r.DefaultIssueListSpec("")
	for _, t := range m.Tabs {
		if t.Kind == TabIssueList && t.ListSourceURL == "" && t.ListSpec.Equal(def) && m.ActiveKey != t.Key {
			m.ActivateTab(t.Key)
			return t
		}
	}
	return m.OpenIssueList(def, "", false)
}

// ApplyIssueList 将草稿查询条件应用到指定列表标签页并重新向服务器请求。
func (m *Model) ApplyIssueList(tabKey string, draft r.IssueListSpec) {
	t := m.findTab(tabKey)
	if t == nil || t.Kind != TabIssueList {
		return
	}
	norm := draft.Clone()
	t.ListSpec = norm.Clone()
	t.ListDraft = norm.Clone()
	t.ListSourceURL = ""
	t.ListLocal = ""
	t.Title = m.IssueListTitle(norm)
	m.EnsureIssueListMeta(norm.ProjectSlug)
	m.LoadIssueList(tabKey, false)
}

// LoadIssueList 异步分页加载指定列表标签页的数据。
func (m *Model) LoadIssueList(tabKey string, next bool) {
	c := m.client
	t := m.findTab(tabKey)
	if c == nil || t == nil || t.Kind != TabIssueList {
		return
	}
	b := &t.ListBucket
	ctx, seq := b.begin(m.ctx)
	post := m.post
	off := 0
	if next {
		off = b.Offset
	} else {
		b.reset()
		t.ListLoaded = false
	}
	b.Busy = true
	b.Err = ""
	spec := t.ListSpec.Clone()
	go func() {
		p, err := c.IssueList(ctx, spec, off, issueListPageSize)
		index := make([]string, len(p.Rows))
		for i, row := range p.Rows {
			index[i] = searchText(row)
		}
		post(func() {
			if seq != b.seq || m.findTab(tabKey) != t || m.client != c {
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
			t.ListLoaded = true
			m.CacheRows(p.Rows)
		})
	}()
}

// IssueListMetaFor 返回合并后的过滤器元数据（HTML 缓存优先 + REST Catalog 兜底）。
func (m *Model) IssueListMetaFor(projectSlug string) r.IssueListMeta {
	slug := strings.TrimSpace(projectSlug)
	var projCat r.ProjectCatalog
	if slug != "" {
		if pid := m.resolveProjectIDBySlug(slug); pid > 0 && m.ProjectCatalogID == pid {
			projCat = m.ProjectCatalog
		}
	} else if m.ProjectCatalogID > 0 {
		projCat = m.ProjectCatalog
	}
	fallback := r.FallbackIssueListMeta(slug, m.Catalog, projCat)
	if m.IssueListMetas != nil {
		if cached, ok := m.IssueListMetas[slug]; ok {
			return r.MergeIssueListMeta(cached, fallback)
		}
		if slug != "" {
			if global, ok := m.IssueListMetas[""]; ok {
				return r.MergeIssueListMeta(global, fallback)
			}
		}
	}
	return fallback
}

func (m *Model) resolveProjectIDBySlug(slug string) int {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return 0
	}
	for _, p := range m.Catalog.Projects {
		if p.Identifier != "" && strings.EqualFold(p.Identifier, slug) {
			return p.ID
		}
	}
	if id, err := strconv.Atoi(slug); err == nil && id > 0 {
		for _, p := range m.Catalog.Projects {
			if p.ID == id {
				return p.ID
			}
		}
		return id
	}
	return 0
}

// EnsureIssueListMeta 防重入异步拉取指定项目（或全局）的问题列表过滤器元数据。
func (m *Model) EnsureIssueListMeta(projectSlug string) {
	c := m.client
	if c == nil {
		return
	}
	slug := strings.TrimSpace(projectSlug)
	if m.IssueListMetas == nil {
		m.IssueListMetas = make(map[string]r.IssueListMeta)
	}
	if m.issueListMetaLoading == nil {
		m.issueListMetaLoading = make(map[string]bool)
	}
	if m.issueListMetaTasks == nil {
		m.issueListMetaTasks = make(map[string]*task)
	}
	if _, loaded := m.IssueListMetas[slug]; loaded || m.issueListMetaLoading[slug] {
		return
	}
	t := m.issueListMetaTasks[slug]
	if t == nil {
		t = &task{}
		m.issueListMetaTasks[slug] = t
	}
	m.issueListMetaLoading[slug] = true
	ctx, seq := t.begin(m.ctx)
	post := m.post
	go func() {
		meta, err := c.FetchIssueListMeta(ctx, slug)
		post(func() {
			if m.client != c || t.seq != seq {
				return
			}
			delete(m.issueListMetaLoading, slug)
			if err != nil {
				return
			}
			m.IssueListMetas[slug] = meta
			for _, tab := range m.Tabs {
				if tab.Kind == TabIssueList && strings.TrimSpace(tab.ListSpec.ProjectSlug) == slug {
					tab.Title = m.IssueListTitle(tab.ListSpec)
				}
			}
		})
	}()
}

// EnsureFilterValues 按需拉取 remote=true 过滤器的枚举选项并写回元数据缓存。
func (m *Model) EnsureFilterValues(projectSlug, field string) {
	c := m.client
	field = strings.TrimSpace(field)
	if c == nil || field == "" {
		return
	}
	slug := strings.TrimSpace(projectSlug)
	key := slug + "|" + field
	if m.filterValLoading == nil {
		m.filterValLoading = make(map[string]bool)
	}
	if m.filterValLoading[key] {
		return
	}
	if m.IssueListMetas != nil {
		if meta, ok := m.IssueListMetas[slug]; ok {
			if def, exists := meta.Filters[field]; exists && len(def.Values) > 0 {
				return
			}
		}
	}
	m.filterValLoading[key] = true
	ctx := m.ctx
	post := m.post
	go func() {
		opts, err := c.FetchFilterValues(ctx, slug, field)
		post(func() {
			delete(m.filterValLoading, key)
			if m.client != c || err != nil || len(opts) == 0 {
				return
			}
			if m.IssueListMetas == nil {
				m.IssueListMetas = make(map[string]r.IssueListMeta)
			}
			meta := m.IssueListMetas[slug]
			if meta.Filters == nil {
				meta.Filters = make(map[string]r.FilterDef)
			}
			def := meta.Filters[field]
			def.Field = field
			def.Values = opts
			meta.Filters[field] = def
			m.IssueListMetas[slug] = meta
		})
	}()
}

func extractIssueIDsForTitle(spec r.IssueListSpec) []string {
	var ids []string
	for _, f := range spec.Filters {
		if !f.Enabled || f.Field != "issue_id" {
			continue
		}
		for _, v := range f.Values {
			for _, part := range strings.Split(strings.NewReplacer("，", ",", " ", ",").Replace(v), ",") {
				p := strings.TrimPrefix(strings.TrimSpace(part), "#")
				if p == "" {
					continue
				}
				if _, err := strconv.Atoi(p); err == nil && !slices.Contains(ids, p) {
					ids = append(ids, p)
				}
			}
		}
	}
	return ids
}

// IssueListTitle 根据列表查询条件生成简洁且有辨识度的标签标题。
func (m *Model) IssueListTitle(spec r.IssueListSpec) string {
	if ids := extractIssueIDsForTitle(spec); len(ids) > 0 {
		if len(ids) == 1 {
			return "问题 #" + ids[0]
		}
		if len(ids) == 2 {
			return fmt.Sprintf("问题 #%s, #%s", ids[0], ids[1])
		}
		return fmt.Sprintf("问题 #%s 等 %d 项", ids[0], len(ids))
	}
	if spec.QueryID > 0 {
		if meta, ok := m.IssueListMetas[strings.TrimSpace(spec.ProjectSlug)]; ok {
			for _, q := range meta.Queries {
				if q.ID == spec.QueryID && strings.TrimSpace(q.Name) != "" {
					return "查询 · " + strings.TrimSpace(q.Name)
				}
			}
		}
		if meta, ok := m.IssueListMetas[""]; ok {
			for _, q := range meta.Queries {
				if q.ID == spec.QueryID && strings.TrimSpace(q.Name) != "" {
					return "查询 · " + strings.TrimSpace(q.Name)
				}
			}
		}
		return fmt.Sprintf("自定义查询 #%d", spec.QueryID)
	}
	if slug := strings.TrimSpace(spec.ProjectSlug); slug != "" {
		name := slug
		for _, p := range m.Catalog.Projects {
			if (p.Identifier != "" && strings.EqualFold(p.Identifier, slug)) || strconv.Itoa(p.ID) == slug {
				if strings.TrimSpace(p.Name) != "" {
					name = strings.TrimSpace(p.Name)
				}
				break
			}
		}
		return name + " · 问题"
	}
	enabled := 0
	for _, f := range spec.Filters {
		if f.Enabled {
			enabled++
		}
	}
	if enabled > 1 || (enabled == 1 && !(spec.Filters[0].Field == "status_id" && spec.Filters[0].Op == "o")) {
		return fmt.Sprintf("问题列表 (%d)", enabled)
	}
	return "问题列表"
}
