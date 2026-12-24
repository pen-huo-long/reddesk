package ui

import (
	"fmt"
	"strings"

	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

func (m *model) attachmentsSection(state *tabViewState, attachments []r.Attachment) {
	if len(attachments) == 0 {
		return
	}
	v.Divider()
	components.Row(func() {
		toggleText := fmt.Sprintf("▸ 附件 (%d)", len(attachments))
		toggleLabel := "展开附件"
		if state.showAttachments {
			toggleText = fmt.Sprintf("▾ 附件 (%d)", len(attachments))
			toggleLabel = "收起附件"
		}
		if components.Hand(components.LabelButton(toggleText, toggleLabel).Ghost().Height(28).PadX(6)).Clicked() {
			state.showAttachments = !state.showAttachments
		}
	})
	if state.showAttachments {
		v.Column().FillWidth().Gap(6).Children(func() {
			for idx, a := range attachments {
				v.Key(fmt.Sprintf("att-row-%d-%d", a.ID, idx))
				m.attachmentRow(state, a)
			}
		})
	}
}

func (m *model) attachmentRow(state *tabViewState, a r.Attachment) {
	if state.openAttachments == nil {
		state.openAttachments = make(map[int]bool)
	}
	isPreviewable := a.ID > 0 && (a.Kind() == "image" || a.Kind() == "video")
	meta := strings.Join(nonempty(
		formatDraftBytes(int64(a.Filesize)),
		a.Author.Name,
		date(a.Created),
	), " · ")
	if !isPreviewable {
		v.Column().FillWidth().Background(theme.Faint).Radius(7).PadX(10).PadY(7).Gap(6).Children(func() {
			v.Row().FillWidth().Items(v.Center).Gap(10).Children(func() {
				v.Text(a.Filename).Bold().Ellipsis().Basis(0).Grow(1)
				if meta != "" {
					components.Small(meta)
				}
			})
			if a.Description != "" {
				components.Small(a.Description)
			}
		})
		return
	}
	expanded := state.openAttachments[a.ID]
	arrow := "▸"
	if expanded {
		arrow = "▾"
	}
	v.Column().FillWidth().Background(theme.Faint).Radius(7).Gap(6).Children(func() {
		btn := components.Hoverable(
			v.ButtonBase("附件 "+a.Filename).FillWidth().Background(theme.Faint).Radius(7).PadX(10).PadY(7),
			theme.Blue, theme.BlueHover,
		).Children(func() {
			v.Row().FillWidth().Items(v.Center).Gap(8).Children(func() {
				v.Text(arrow).FontSize(12).Color(theme.InkMuted).Shrink(0)
				v.Text(a.Filename).Bold().Ellipsis().Basis(0).Grow(1)
				if meta != "" {
					components.Small(meta)
				}
			})
		})
		if btn.Clicked() {
			state.openAttachments[a.ID] = !expanded
		}
		if a.Description != "" {
			v.Row().PadX(10).Children(func() {
				components.Small(a.Description)
			})
		}
		if expanded {
			v.Column().FillWidth().PadX(10).PadBottom(8).Gap(6).Children(func() {
				m.media(state, a)
			})
		}
	})
}
