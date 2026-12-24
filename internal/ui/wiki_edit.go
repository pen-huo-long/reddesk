package ui

import (
	"errors"
	"fmt"

	"github.com/vivaui/viva/app"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

func (m *model) pickWikiFiles(tabKey string) {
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
					m.WikiDraft(tabKey).Err = "打开文件选择器失败：" + err.Error()
				}
			})
			return
		}
		if len(paths) == 0 {
			return
		}
		post(func() {
			if m.Connected() {
				m.AddWikiFiles(tabKey, paths)
			}
		})
	}()
}

func (m *model) wikiEditPanel(tab *workbench.Tab) {
	d := m.WikiDraft(tab.Key)
	state := m.viewState(tab.Key)
	rctx := m.richContextFor(tab)
	localImgs, localVer := workbench.LocalImages(d.Attachments)
	editorCtx := rctx
	editorCtx.localImages = localImgs
	editorCtx.localVer = localVer

	v.Column().Disabled(d.Submitting).Basis(0).Grow(1).FillWidth().Background(theme.Faint).Border(1, theme.Border).Radius(10).Pad(14).Gap(10).Children(func() {
		components.Row(func() {
			components.Title(fmt.Sprintf("编辑 Wiki · %s", tab.Wiki.Title))
			v.Spacer()
		})

		wikiScroll := v.Scroll().Basis(0).Grow(1).FillWidth().AlwaysScrollbars().PadRight(10).Gap(10)
		if pst := wikiScroll.ScrollState(); pst != nil && state.wikiEditScrollToBottom > 0 {
			if pst.Max() > 0 {
				pst.ScrollTo(pst.Max())
			}
			state.wikiEditScrollToBottom--
		}
		wikiScroll.Draw(func(d *v.DrawContext) {
			if state.wikiEditScrollToBottom > 0 {
				d.Frame.RequestRelayout()
			}
		}).Children(func() {
			v.Column().FillWidth().Gap(10).Children(func() {
				v.Column().FillWidth().Gap(4).Children(func() {
					components.Small("正文（支持 Textile 语法）")
					m.richEditor(richEditorConfig{
						ID:          "Wiki正文",
						FieldLabel:  "Wiki 正文",
						Placeholder: "输入 Wiki 内容，支持 Textile 语法；可直接粘贴截图或文件上传…",
						Text:        &d.Text,
						Mode:        &d.Mode,
						Height:      320,
						State:       state,
						Ctx:         editorCtx,
						Attachments: tab.Wiki.Attachments,
						OnPasteFiles: func(paths []string) {
							m.AddWikiFiles(tab.Key, paths)
						},
						OnPasteImage: func(filename string, data []byte) {
							m.AddWikiBytes(tab.Key, filename, data)
						},
						OnResize: func(_ float32, _ bool) {
							state.wikiEditScrollToBottom = 2
						},
					})
				})

				v.Column().FillWidth().Gap(4).Children(func() {
					components.Small("变更说明（可选）")
					v.TextField(&d.Comments, "Wiki 变更说明", "简要说明此次修改内容").FillWidth()
				})

				components.Row(func() {
					if components.Hand(components.LabelButton("添加附件", "添加 Wiki 附件").Outline().Disabled(d.Submitting)).Clicked() {
						m.pickWikiFiles(tab.Key)
					}
				})

				if len(d.Attachments) > 0 {
					v.Column().FillWidth().Gap(6).Children(func() {
						for _, att := range d.Attachments {
							v.Key(fmt.Sprintf("wiki-att-%d", att.ID))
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
									if components.Hand(components.LabelButton("重试", "重试 Wiki 附件 "+att.Filename).Outline()).Clicked() {
										m.RetryWikiAttachment(tab.Key, att.ID)
									}
								default:
									v.Text("已就绪").FontSize(12).Color(theme.Success)
								}
								if components.Hand(components.LabelButton("移除", "移除 Wiki 附件 "+att.Filename).Ghost().Disabled(d.Submitting)).Clicked() {
									m.RemoveWikiAttachment(tab.Key, att.ID)
								}
							})
						}
					})
				}
			})
		})

		if d.Err != "" {
			v.Wrap(d.Err).FillWidth().Color(theme.Warn)
		}

		components.Row(func() {
			v.Spacer()
			if components.Hand(components.LabelButton("取消", "取消 Wiki 编辑").Outline().Disabled(d.Submitting)).Clicked() {
				m.requestCancelWikiEdit(tab.Key)
			}
			saveLabel := "保存 Wiki"
			if d.Submitting {
				saveLabel = "保存中…"
			} else if d.Uploading() {
				saveLabel = "上传中…"
			}
			if components.Hand(components.LabelButton(saveLabel, "保存 Wiki").Primary().Disabled(d.Submitting || d.Uploading())).Clicked() {
				m.SubmitWikiEdit(tab.Key)
			}
		})
	})
}
