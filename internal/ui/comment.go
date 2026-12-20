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
	v.Column().FillWidth().Background(theme.Faint).Radius(9).Pad(12).Gap(8).Children(func() {
		components.Row(func() {
			components.Title("发表评论")
			v.Spacer()
			editBtn := v.Button("编辑").Label("编辑评论")
			if !draft.Preview {
				editBtn = editBtn.Primary()
			} else {
				editBtn = editBtn.Outline()
			}
			if components.Hand(editBtn).Clicked() {
				draft.Preview = false
			}
			previewBtn := v.Button("预览").Label("预览评论")
			if draft.Preview {
				previewBtn = previewBtn.Primary()
			} else {
				previewBtn = previewBtn.Outline()
			}
			if components.Hand(previewBtn).Clicked() {
				draft.Preview = true
			}
			if components.Hand(v.Button("添加附件").Outline().Disabled(draft.Submitting).Label("添加评论附件")).Clicked() {
				m.pickCommentFiles(x.ID)
			}
		})

		if !draft.Preview {
			v.TextArea(&draft.Notes, "评论内容", "输入评论内容，支持 Markdown 与常用 Textile…").FillWidth().Height(108)
		} else {
			v.Column().FillWidth().Background(theme.White).Radius(7).Pad(10).Children(func() {
				if strings.TrimSpace(draft.Notes) == "" {
					components.Small("暂无可预览内容")
				} else {
					m.rich(state, "评论预览", draft.Notes, rctx, x.Attachments)
				}
			})
		}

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
							if components.Hand(v.Button("重试").Outline().Label("重试附件 " + att.Filename)).Clicked() {
								m.RetryCommentAttachment(x.ID, att.ID)
							}
						default:
							v.Text("已就绪").FontSize(12).Color(theme.Success)
						}
						if components.Hand(v.Button("移除").Ghost().Disabled(draft.Submitting).Label("移除附件 " + att.Filename)).Clicked() {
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
			v.Checkbox(&draft.Private, "私有备注")
			v.Spacer()
			hasDraft := strings.TrimSpace(draft.Notes) != "" || len(draft.Attachments) > 0 || draft.Private || draft.Err != ""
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
			if components.Hand(v.Button(submitLabel).Primary().Disabled(!canSend).Label("发送评论")).Clicked() {
				m.SubmitComment(x.ID)
			}
		})
	})
}
