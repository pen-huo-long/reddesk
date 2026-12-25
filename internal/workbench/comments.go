package workbench

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	r "reddesk/internal/redmine"
)

// ── 评论草稿 ──────────────────────────────────────────────────────────────────

type CommentDraft struct {
	Notes       string
	Private     bool
	Preview     bool
	Mode        string // "edit", "preview", "split"
	Attachments []DraftAttachment
	Submitting  bool
	Err         string
}

func (d *CommentDraft) Uploading() bool {
	if d == nil {
		return false
	}
	return hasUploading(d.Attachments)
}

func (m *Model) CommentDraft(issueID int) *CommentDraft {
	if m.CommentDrafts == nil {
		m.CommentDrafts = make(map[int]*CommentDraft)
	}
	d := m.CommentDrafts[issueID]
	if d == nil {
		d = &CommentDraft{Mode: "edit"}
		m.CommentDrafts[issueID] = d
	} else if d.Mode == "" {
		d.Mode = "edit"
	}
	return d
}

func (m *Model) QuoteJournal(issueID int, author, notes string) {
	if issueID <= 0 {
		return
	}
	d := m.CommentDraft(issueID)
	who := strings.TrimSpace(author)
	if who == "" {
		who = "未知用户"
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(notes), "\r\n", "\n"), "\n")
	var b strings.Builder
	if strings.TrimSpace(d.Notes) != "" {
		b.WriteString(strings.TrimRight(d.Notes, "\n"))
		b.WriteString("\n\n")
	}
	b.WriteString("> ")
	b.WriteString(who)
	b.WriteString(" 写道：\n")
	for _, line := range lines {
		b.WriteString("> ")
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	d.Notes = b.String()
	d.Preview = false
	if d.Mode == "preview" {
		d.Mode = "edit"
	}
	d.Err = ""
}

func (m *Model) AddCommentFiles(issueID int, paths []string) {
	if issueID <= 0 || m.client == nil || len(paths) == 0 {
		return
	}
	d := m.CommentDraft(issueID)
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
			cur := m.CommentDrafts[issueID]
			if cur == nil {
				return nil
			}
			return &cur.Attachments
		}, id, p)
	}
}

func (m *Model) AddCommentBytes(issueID int, filename string, data []byte) {
	if issueID <= 0 || m.client == nil || len(data) == 0 {
		return
	}
	d := m.CommentDraft(issueID)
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
		cur := m.CommentDrafts[issueID]
		if cur == nil {
			return nil
		}
		return &cur.Attachments
	}, id, filename, copied)
}

func (m *Model) RemoveCommentAttachment(issueID int, id uint64) {
	d := m.CommentDrafts[issueID]
	if d == nil {
		return
	}
	d.Attachments = slices.DeleteFunc(d.Attachments, func(a DraftAttachment) bool { return a.ID == id })
}

func (m *Model) RetryCommentAttachment(issueID int, id uint64) {
	d := m.CommentDrafts[issueID]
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
		cur := m.CommentDrafts[issueID]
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

func (m *Model) ClearCommentDraft(issueID int) {
	d := m.CommentDrafts[issueID]
	if d == nil || d.Submitting {
		return
	}
	*d = CommentDraft{Mode: "edit"}
}

func (m *Model) SubmitComment(issueID int) {
	if issueID <= 0 || m.client == nil {
		return
	}
	d := m.CommentDraft(issueID)
	if d.Submitting || d.Uploading() {
		return
	}
	notes := strings.TrimSpace(d.Notes)
	if notes == "" && len(d.Attachments) == 0 {
		d.Err = "请输入评论内容或添加附件"
		return
	}
	uploads, err := collectUploadTokens(d.Attachments)
	if err != nil {
		d.Err = err.Error()
		return
	}
	d.Submitting = true
	d.Err = ""
	priv := d.Private
	original := d.Notes
	sent := make(map[uint64]bool, len(d.Attachments))
	for _, a := range d.Attachments {
		sent[a.ID] = true
	}
	c := m.client
	ctx := m.ctx
	post := m.post
	go func() {
		err := c.AddComment(ctx, issueID, notes, priv, uploads)
		post(func() {
			if m.client != c {
				return
			}
			cur := m.CommentDrafts[issueID]
			if cur != d {
				return
			}
			cur.Submitting = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				cur.Err = err.Error()
				return
			}
			cur.Attachments = slices.DeleteFunc(cur.Attachments, func(a DraftAttachment) bool { return sent[a.ID] })
			if cur.Notes == original && len(cur.Attachments) == 0 && cur.Private == priv {
				*cur = CommentDraft{Mode: "edit"}
			} else {
				// Keep replacements intact. Only strip the unchanged prefix on append.
				cur.Notes = strings.TrimPrefix(cur.Notes, original)
			}
			m.Message = "评论已发送"
			m.ReloadTab(fmt.Sprintf("issue:%d", issueID))
		})
	}()
}

type JournalEdit struct {
	Original                  r.JournalRevision
	Notes, Mode, Err          string
	Delete, Submitting, Stale bool
}

func (m *Model) BeginJournalEdit(t *Tab, index int, remove bool) {
	if t == nil || t.JournalEdit != nil || index < 0 || index >= len(t.Issue.Journals) {
		return
	}
	rev := t.Issue.JournalRevision(index)
	if m.UserID <= 0 || rev.AuthorID != m.UserID || rev.JournalID <= 0 || rev.Notes == "" {
		return
	}
	t.JournalEdit = &JournalEdit{Original: rev, Notes: rev.Notes, Mode: "edit", Delete: remove}
}

func (m *Model) SubmitJournalEdit(t *Tab) {
	d := t.JournalEdit
	if d == nil || d.Submitting || d.Stale || m.client == nil || m.UserID != d.Original.AuthorID || t.Issue.ID != d.Original.IssueID {
		return
	}
	notes := d.Notes
	if d.Delete {
		notes = ""
	} else if strings.TrimSpace(notes) == "" || notes == d.Original.Notes {
		return
	}
	d.Submitting, d.Err = true, ""
	c, ctx, post, rev := m.client, m.ctx, m.post, d.Original
	go func() {
		err := c.UpdateJournal(ctx, rev, notes)
		post(func() {
			if c != m.client || m.findTab(t.Key) != t || t.JournalEdit != d {
				return
			}
			d.Submitting = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				d.Err = err.Error()
				return
			}
			t.JournalEdit = nil
			m.Message = "评论已更新"
			if notes == "" {
				m.Message = "评论已删除"
			}
			m.ReloadTab(t.Key)
		})
	}()
}
