package ui

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/theme"
	"reddesk/internal/workbench"
)

var (
	anchorPunctuation = regexp.MustCompile(`[^\s\-\pL\pM\pN\p{Pc}]`)
	anchorSpace       = regexp.MustCompile(`\s+(-+\s*)?`)
)

func webAnchor(title string) string {
	return anchorSpace.ReplaceAllString(anchorPunctuation.ReplaceAllString(title, ""), "-")
}

// Number headings in document order, including comments outside the viewport.
func (state *tabViewState) indexHeadings(tab *workbench.Tab) {
	state.pageHeadings = make(map[string][]tocHeading)
	state.headingNotes = nil
	counts := map[string]int{}
	add := func(id, src string, note int) {
		if !strings.Contains(src, ". ") {
			return
		}
		headings := extractHeadings(visibleTextile(src))
		if len(headings) == 0 {
			return
		}
		for i := range headings {
			h := &headings[i]
			h.index = len(state.headingNotes)
			state.headingNotes = append(state.headingNotes, note)
			base := webAnchor(h.title)
			counts[base]++
			h.anchor = base
			if counts[base] > 1 {
				h.anchor = fmt.Sprintf("%s-%d", base, counts[base])
			}
			if h.anchor != "" {
				state.headingAnchorIndex[h.anchor] = h.index
			}
		}
		state.pageHeadings[id] = headings
	}
	if tab.Kind == workbench.TabWiki {
		add("Wiki", tab.Wiki.Text, 0)
		return
	}
	add("描述", tab.Issue.Description, 0)
	for i, j := range tab.Issue.Journals {
		if strings.Contains(j.Notes, ". ") {
			add(fmt.Sprintf("评论 %d", i), j.Notes, i+1)
		}
	}
}

func (state *tabViewState) jumpHeading(idx int) {
	clearNoteHighlight(state)
	state.jumpToHeadingIdx = idx
	state.highlightHeadingIdx = idx
	state.jumpToHeadingFrames = 6
	state.pinHeading = true
	state.jumpToNote, state.scrollToBottom, state.jumpToComments = 0, 0, 0
	if idx >= 0 && idx < len(state.headingNotes) {
		state.targetNote = state.headingNotes[idx]
		if state.targetNote > 0 {
			state.notes = ""
		}
	}
}

func (m *model) copyDetailLink(fragment string) {
	raw := m.TabWebURL(m.ActiveTab())
	u, err := url.Parse(raw)
	if err != nil || raw == "" {
		return
	}
	u.Fragment = fragment
	if v.SetClipboardText(u.String()) != nil {
		m.Message = "复制链接失败"
		return
	}
	m.Message = "链接已复制"
}

// Use the final typeset caret so the marker follows wrapped or styled titles
// without changing layout or intercepting selection on the heading itself.
func (m *model) paintAnchor(d *v.DrawContext, doc *richDocument, anchor string) {
	page := v.CurrentPage()
	if doc == nil || page == nil || !page.GetPointerIn() || !pointInRectPad(page.GetPointer(), d.Rect, 0) {
		return
	}
	end, ok := doc.CaretAt(doc.TextLen())
	if !ok {
		return
	}
	b := gfx.Rect{X: min(end.X+2, d.Rect.X+d.Rect.Width-22), Y: end.Y, Width: 22, Height: end.Height}
	id := gfx.Item(0x50000000 + int(doc.imgHitSeed&0xfffffff))
	ink := theme.InkMuted
	if pointInRectPad(page.GetPointer(), b, 0) {
		ink = theme.Text
	}
	d.Canvas.LabelCenter("¶", b, gfx.TextStyle{Size: 18, Color: ink})
	d.Canvas.HitWithOptions(id, b, "复制标题链接 "+anchor, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	if d.Canvas.Clicked(id) {
		m.copyDetailLink(anchor)
	}
}
