package workbench

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	r "reddesk/internal/redmine"
)

// WikiEditDraft 管理单个 Wiki 标签页的编辑草稿、附件与版本并发提交。
type WikiEditDraft struct {
	Open        bool
	Project     string
	Title       string
	BaseText    string
	BaseVersion int
	Text        string
	Comments    string
	Mode        string // "edit", "preview", "split"
	Attachments []DraftAttachment
	Submitting  bool
	Err         string
}

func (d *WikiEditDraft) Uploading() bool {
	if d == nil {
		return false
	}
	return hasUploading(d.Attachments)
}

func (m *Model) WikiDraft(tabKey string) *WikiEditDraft {
	if m.WikiDrafts == nil {
		m.WikiDrafts = make(map[string]*WikiEditDraft)
	}
	d := m.WikiDrafts[tabKey]
	if d == nil {
		d = &WikiEditDraft{Mode: "edit"}
		m.WikiDrafts[tabKey] = d
	} else if d.Mode == "" {
		d.Mode = "edit"
	}
	return d
}

func (m *Model) OpenWikiEdit(tab *Tab) {
	if tab == nil || tab.Kind != TabWiki || tab.Wiki.Title == "" {
		return
	}
	d := m.WikiDraft(tab.Key)
	if !d.Open && (d.Title != tab.Wiki.Title || d.Project != tab.Row.Project || d.BaseVersion != tab.Wiki.Version) {
		*d = WikiEditDraft{
			Open:        true,
			Project:     tab.Row.Project,
			Title:       tab.Wiki.Title,
			BaseText:    tab.Wiki.Text,
			BaseVersion: tab.Wiki.Version,
			Text:        tab.Wiki.Text,
			Mode:        "split",
		}
		return
	}
	d.Open = true
	d.Err = ""
}

func (m *Model) HideWikiEdit(tabKey string) {
	d := m.WikiDrafts[tabKey]
	if d == nil {
		return
	}
	d.Open = false
}

func (d *WikiEditDraft) HasChanges() bool {
	if d == nil {
		return false
	}
	return d.Text != d.BaseText || strings.TrimSpace(d.Comments) != "" || len(d.Attachments) > 0
}

func (m *Model) CloseWikiEdit(tabKey string) {
	d := m.WikiDrafts[tabKey]
	if d == nil || d.Submitting {
		return
	}
	delete(m.WikiDrafts, tabKey)
}

func (m *Model) AddWikiFiles(tabKey string, paths []string) {
	if tabKey == "" || m.client == nil || len(paths) == 0 {
		return
	}
	d := m.WikiDraft(tabKey)
	d.Err = ""
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		m.uploadSeq++
		id := m.uploadSeq
		d.Attachments = append(d.Attachments, DraftAttachment{
			ID:        id,
			Path:      p,
			Filename:  filepath.Base(p),
			Uploading: true,
		})
		m.startUploadFor(func() *[]DraftAttachment {
			cur := m.WikiDrafts[tabKey]
			if cur == nil {
				return nil
			}
			return &cur.Attachments
		}, id, p)
	}
}

func (m *Model) AddWikiBytes(tabKey, filename string, data []byte) {
	if tabKey == "" || m.client == nil || len(data) == 0 {
		return
	}
	d := m.WikiDraft(tabKey)
	d.Err = ""
	m.uploadSeq++
	id := m.uploadSeq
	copied := slices.Clone(data)
	var prev []byte
	if isImageFilename(filename) && len(copied) <= 12<<20 {
		prev = copied
	}
	d.Attachments = append(d.Attachments, DraftAttachment{
		ID:          id,
		Filename:    filename,
		Size:        int64(len(copied)),
		Uploading:   true,
		PreviewData: prev,
	})
	m.startUploadBytesFor(func() *[]DraftAttachment {
		cur := m.WikiDrafts[tabKey]
		if cur == nil {
			return nil
		}
		return &cur.Attachments
	}, id, filename, copied)
}

func (m *Model) RemoveWikiAttachment(tabKey string, id uint64) {
	d := m.WikiDrafts[tabKey]
	if d == nil {
		return
	}
	d.Attachments = slices.DeleteFunc(d.Attachments, func(a DraftAttachment) bool { return a.ID == id })
}

func (m *Model) RetryWikiAttachment(tabKey string, id uint64) {
	d := m.WikiDrafts[tabKey]
	if d == nil || m.client == nil {
		return
	}
	idx := slices.IndexFunc(d.Attachments, func(a DraftAttachment) bool { return a.ID == id })
	if idx < 0 || d.Attachments[idx].Uploading {
		return
	}
	att := &d.Attachments[idx]
	att.Uploading = true
	att.Err = ""
	att.Token = ""
	getter := func() *[]DraftAttachment {
		cur := m.WikiDrafts[tabKey]
		if cur == nil {
			return nil
		}
		return &cur.Attachments
	}
	if att.Path != "" {
		m.startUploadFor(getter, id, att.Path)
	} else {
		m.startUploadBytesFor(getter, id, att.Filename, att.PreviewData)
	}
}

func (m *Model) SubmitWikiEdit(tabKey string) {
	if tabKey == "" || m.client == nil {
		return
	}
	d := m.WikiDraft(tabKey)
	if d.Submitting || d.Uploading() {
		return
	}
	if d.Project == "" || d.Title == "" {
		d.Err = "无效 Wiki 页面"
		return
	}
	uploads, err := collectUploadTokens(d.Attachments)
	if err != nil {
		d.Err = err.Error()
		return
	}
	if d.Text == d.BaseText && len(uploads) == 0 && strings.TrimSpace(d.Comments) == "" {
		d.Err = "没有检测到内容变更"
		return
	}
	req := r.UpdateWikiRequest{
		Project:  d.Project,
		Title:    d.Title,
		Text:     d.Text,
		Comments: d.Comments,
		Version:  d.BaseVersion,
		Uploads:  uploads,
	}
	d.Submitting = true
	d.Err = ""
	c := m.client
	ctx := m.ctx
	post := m.post
	go func() {
		err := c.UpdateWiki(ctx, req)
		post(func() {
			if m.client != c {
				return
			}
			cur := m.WikiDraft(tabKey)
			cur.Submitting = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				cur.Err = err.Error()
				return
			}
			*cur = WikiEditDraft{Mode: "edit"}
			m.Message = "Wiki 已更新"
			m.ReloadTab(tabKey)
		})
	}()
}
