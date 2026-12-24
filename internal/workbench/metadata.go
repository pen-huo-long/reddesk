package workbench

import (
	"slices"
	"strconv"
	"strings"

	r "reddesk/internal/redmine"
)

const maxIssueSchemas = 128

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
