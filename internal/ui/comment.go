package ui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/vivaui/viva/app"
	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

func (m *model) pickCommentFiles(issueID int) {
	post := m.updates.post
	go func() {
		paths, err := app.OpenFiles(app.OpenFileOptions{
			Title:         "选择要上传的附件",
			AllowMultiple: true,
		})
		if err != nil {
			if errors.Is(err, app.ErrCanceled) {
				return
			}
			post(func() {
				if m.Connected() {
					m.CommentDraft(issueID).Err = "打开文件选择器失败：" + err.Error()
				}
			})
			return
		}
		if len(paths) == 0 {
			return
		}
		post(func() {
			if m.Connected() {
				m.AddCommentFiles(issueID, paths)
			}
		})
	}()
}

func formatDraftBytes(n int64) string {
	switch {
	case n <= 0:
		return ""
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func (m *model) commentComposer(state *tabViewState, x *r.Issue, rctx richContext) {
	draft := m.CommentDraft(x.ID)
	localImgs, localVer := workbench.LocalImages(draft.Attachments)
	editorCtx := rctx
	editorCtx.localImages = localImgs
	editorCtx.localVer = localVer

	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(8).Children(func() {
		components.Row(func() {
			components.Title("发表评论")
			v.Spacer()
			if components.Hand(components.LabelButton("添加附件", "添加评论附件").Outline().Disabled(draft.Submitting)).Clicked() {
				m.pickCommentFiles(x.ID)
			}
			if components.Hand(components.LabelButton("收起", "收起评论输入").Ghost().Disabled(draft.Submitting)).Clicked() {
				state.commentComposerOpen = false
			}
		})

		m.richEditor(richEditorConfig{
			ID:          "评论",
			FieldLabel:  "评论内容",
			Placeholder: "输入评论内容，支持 Textile 语法；可直接粘贴截图或文件上传…",
			Text:        &draft.Notes,
			Mode:        &draft.Mode,
			Height:      116,
			State:       state,
			Ctx:         editorCtx,
			Attachments: x.Attachments,
			OnPasteFiles: func(paths []string) {
				m.AddCommentFiles(x.ID, paths)
			},
			OnPasteImage: func(filename string, data []byte) {
				m.AddCommentBytes(x.ID, filename, data)
			},
			OnResize: func(_ float32, _ bool) {
				state.scrollToBottom = 2
			},
		})

		if len(draft.Attachments) > 0 {
			v.Column().FillWidth().Gap(6).Children(func() {
				for _, att := range draft.Attachments {
					v.Key(fmt.Sprintf("draft-att-%d", att.ID))
					v.Row().FillWidth().Background(theme.White).Radius(6).PadX(10).PadY(6).Items(v.Center).Gap(8).Children(func() {
						v.Text(att.Filename).Bold().Ellipsis().Basis(0).Grow(1)
						if sz := formatDraftBytes(att.Size); sz != "" {
							components.Small(sz)
						}
						switch {
						case att.Uploading:
							components.Small("上传中…")
						case att.Err != "":
							v.Text(att.Err).FontSize(12).Color(theme.Warn)
							if components.Hand(components.LabelButton("重试", "重试附件 "+att.Filename).Outline()).Clicked() {
								m.RetryCommentAttachment(x.ID, att.ID)
							}
						default:
							v.Text("已就绪").FontSize(12).Color(theme.Success)
						}
						if components.Hand(components.LabelButton("移除", "移除附件 "+att.Filename).Ghost().Disabled(draft.Submitting)).Clicked() {
							m.RemoveCommentAttachment(x.ID, att.ID)
						}
					})
				}
			})
		}

		if draft.Err != "" {
			v.Wrap(draft.Err).FillWidth().Color(theme.Warn)
		}

		components.Row(func() {
			v.Spacer()
			hasDraft := strings.TrimSpace(draft.Notes) != "" || len(draft.Attachments) > 0 || draft.Err != ""
			if components.Hand(v.Button("清空草稿").Outline().Disabled(!hasDraft || draft.Submitting)).Clicked() {
				m.ClearCommentDraft(x.ID)
			}
			uploading := draft.Uploading()
			submitLabel := "发送评论"
			if draft.Submitting {
				submitLabel = "发送中…"
			} else if uploading {
				submitLabel = "上传中…"
			}
			canSend := !draft.Submitting && !uploading && (strings.TrimSpace(draft.Notes) != "" || len(draft.Attachments) > 0)
			if components.Hand(components.LabelButton(submitLabel, "发送评论").Primary().Disabled(!canSend)).Clicked() {
				m.SubmitComment(x.ID)
			}
		})
	})
}
