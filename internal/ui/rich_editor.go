package ui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

const (
	minEditorHeight float32 = 96
	maxEditorHeight float32 = 960
)

type editorSyncState struct {
	owner                    *tabViewState
	field                    v.Field
	boundPtr                 *string
	lastSrc                  string
	lastEditY                float32
	lastPreviewY             float32
	initialized              bool
	previewOriginY           float32
	previewOriginSet         bool
	previewDocs              []*richDocument
	previewText, pendingText string
	previewDue               time.Time
	anchors                  []scrollAnchor
	anchorRaw                string
	anchorRows               int
	anchorLineH              float32
	anchorEditMax            float32
	anchorPrevMax            float32
	anchorDocH               float32
	anchorDocCount           int
	anchorDocSig             string
	anchorValid              bool
}

type scrollAnchor struct {
	editY    float32
	previewY float32
}

var (
	anchorStripPrefix  = regexp.MustCompile(`^(?:h[1-6]\.\s+|bq\.\s+|bc(?:\([^()]*\))?\.\s+|\*+\s+|#+\s+|>\s*)`)
	anchorStripSpan    = regexp.MustCompile(`%\{[^{}\n]*\}`)
	anchorPureImage    = regexp.MustCompile(`^!.*!$`)
	anchorInlineLink   = regexp.MustCompile(`"([^"]+)":https?://[^\s<>"'）)]+`)
	anchorInlineImgAny = regexp.MustCompile(`![^!\n]+!`)
)

func (m *model) editorSyncState(id string) *editorSyncState {
	if m.editorStates == nil {
		m.editorStates = make(map[string]*editorSyncState)
	}
	st := m.editorStates[id]
	if st == nil {
		st = &editorSyncState{}
		m.editorStates[id] = st
	}
	return st
}

func mapScrollForward(anchors []scrollAnchor, editY float32) float32 {
	if len(anchors) == 0 {
		return editY
	}
	if editY <= anchors[0].editY {
		return anchors[0].previewY
	}
	for i := 1; i < len(anchors); i++ {
		prev, cur := anchors[i-1], anchors[i]
		if editY <= cur.editY {
			span := cur.editY - prev.editY
			if span <= 0.001 {
				return cur.previewY
			}
			t := (editY - prev.editY) / span
			return prev.previewY + t*(cur.previewY-prev.previewY)
		}
	}
	return anchors[len(anchors)-1].previewY
}

func mapScrollBackward(anchors []scrollAnchor, previewY float32) float32 {
	if len(anchors) == 0 {
		return previewY
	}
	if previewY <= anchors[0].previewY {
		return anchors[0].editY
	}
	for i := 1; i < len(anchors); i++ {
		prev, cur := anchors[i-1], anchors[i]
		if previewY <= cur.previewY {
			span := cur.previewY - prev.previewY
			if span <= 0.001 {
				return cur.editY
			}
			t := (previewY - prev.previewY) / span
			return prev.editY + t*(cur.editY-prev.editY)
		}
	}
	return anchors[len(anchors)-1].editY
}

func anchorNeedle(rawLine string) string {
	s := strings.TrimSpace(rawLine)
	if s == "" || anchorPureImage.MatchString(s) || strings.HasPrefix(s, "<pre") || strings.HasPrefix(s, "</pre") || strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~") {
		return ""
	}
	if isPipeTableRow(s) || isMarkdownTableSeparator(s) {
		return ""
	}
	s = anchorStripPrefix.ReplaceAllString(s, "")
	s = anchorInlineLink.ReplaceAllString(s, "$1")
	s = anchorInlineImgAny.ReplaceAllString(s, "")
	s = anchorStripSpan.ReplaceAllString(s, "")
	s = strings.NewReplacer("*", "", "_", "", "@", "", "%", "", "`", "").Replace(s)
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) < 2 {
		return ""
	}
	runes := []rune(s)
	if len(runes) > 20 {
		runes = runes[:20]
	}
	return strings.TrimSpace(string(runes))
}

func buildScrollAnchors(raw string, rows []gfx.TextRow, lineH, editMax float32, docs []*richDocument, originY float32, originSet bool, previewMax float32) []scrollAnchor {
	const searchWindow = 800
	anchors := []scrollAnchor{{editY: 0, previewY: 0}}
	if len(docs) > 0 && lineH > 0 && len(rows) > 0 && editMax > 0 && previewMax > 0 {
		docIdx := 0
		plainPos := 0
		findIn := func(dIdx, from int, needle string) (found int, ok bool) {
			if dIdx < 0 || dIdx >= len(docs) || docs[dIdx] == nil {
				return 0, false
			}
			p := docs[dIdx].PlainText()
			if from >= len(p) {
				return 0, false
			}
			end := min(from+searchWindow, len(p))
			rel := strings.Index(p[from:end], needle)
			if rel < 0 {
				return 0, false
			}
			return from + rel, true
		}
		for rowIdx, row := range rows {
			if row.Start < 0 || row.End > len(raw) || row.Start >= row.End {
				continue
			}
			needle := anchorNeedle(raw[row.Start:row.End])
			if needle == "" {
				continue
			}
			found, ok := findIn(docIdx, plainPos, needle)
			if !ok && docIdx+1 < len(docs) {
				if nf, nok := findIn(docIdx+1, 0, needle); nok {
					docIdx++
					found, ok = nf, true
				}
			}
			if !ok {
				continue
			}
			doc := docs[docIdx]
			rect, cok := doc.CaretAt(found)
			if !cok {
				continue
			}
			ey := float32(rowIdx) * lineH
			py := rect.Y - doc.paintY
			if originSet {
				py = rect.Y - originY
			}
			last := anchors[len(anchors)-1]
			if ey > last.editY+0.5 && ey <= editMax-0.5 && py > last.previewY+0.5 && py <= previewMax-0.5 {
				anchors = append(anchors, scrollAnchor{editY: ey, previewY: py})
				plainPos = found + len(needle)
			}
		}
	}
	if editMax > 0 || previewMax > 0 {
		last := anchors[len(anchors)-1]
		if editMax > last.editY || previewMax > last.previewY {
			anchors = append(anchors, scrollAnchor{editY: max(editMax, last.editY), previewY: max(previewMax, last.previewY)})
		}
	}
	return anchors
}

func (m *model) syncSplitScroll(st *editorSyncState, raw string, previewScroll v.Box, docs []*richDocument) {
	area := st.field.GetArea()
	pst := previewScroll.ScrollState()
	if area == nil || !area.Painted || pst == nil {
		return
	}
	editMax := max(float32(len(area.Rows))*area.LineHeight-area.Content.Height, 0)
	previewMax := pst.Max()
	// 若任意一侧尚未超过可视高度（如单张大图仅右侧需要滚动），不锁死可滚动侧
	if editMax <= 0.5 || previewMax <= 0.5 {
		st.lastEditY = area.Scroll
		st.lastPreviewY = pst.Offset
		st.initialized = true
		return
	}
	if !st.initialized {
		st.lastEditY = area.Scroll
		st.lastPreviewY = pst.Offset
		st.initialized = true
		return
	}
	dEdit := float32(math.Abs(float64(area.Scroll - st.lastEditY)))
	dPrev := float32(math.Abs(float64(pst.Offset - st.lastPreviewY)))
	if dEdit < 0.5 && dPrev < 0.5 {
		return
	}
	var docH float32
	var sigB strings.Builder
	for _, d := range docs {
		if d == nil {
			continue
		}
		docH += d.Height()
		sigB.WriteString(fmt.Sprintf("%d:%d|", len(d.rawSrc), int(d.Height())))
	}
	docSig := sigB.String()
	if !st.anchorValid ||
		st.anchorRaw != raw ||
		st.anchorRows != len(area.Rows) ||
		st.anchorLineH != area.LineHeight ||
		st.anchorEditMax != editMax ||
		st.anchorPrevMax != previewMax ||
		st.anchorDocH != docH ||
		st.anchorDocCount != len(docs) ||
		st.anchorDocSig != docSig {
		st.anchors = buildScrollAnchors(raw, area.Rows, area.LineHeight, editMax, docs, st.previewOriginY, st.previewOriginSet, previewMax)
		st.anchorRaw = raw
		st.anchorRows = len(area.Rows)
		st.anchorLineH = area.LineHeight
		st.anchorEditMax = editMax
		st.anchorPrevMax = previewMax
		st.anchorDocH = docH
		st.anchorDocCount = len(docs)
		st.anchorDocSig = docSig
		st.anchorValid = true
	}
	anchors := st.anchors
	if dEdit >= 0.5 && dEdit >= dPrev {
		targetPrev := min(max(mapScrollForward(anchors, area.Scroll), 0), previewMax)
		pst.ScrollTo(targetPrev)
		st.lastEditY = area.Scroll
		st.lastPreviewY = targetPrev
		return
	}
	targetEdit := min(max(mapScrollBackward(anchors, pst.Offset), 0), editMax)
	area.ScrollBy(targetEdit - area.Scroll)
	st.lastEditY = area.Scroll
	st.lastPreviewY = pst.Offset
}

type richEditorConfig struct {
	ID           string
	FieldLabel   string
	Placeholder  string
	Text         *string
	Mode         *string // "edit", "preview", "split"
	Height       float32
	State        *tabViewState
	Ctx          richContext
	Attachments  []r.Attachment
	OnPasteFiles func([]string)
	OnPasteImage func(filename string, data []byte)
	OnResize     func(newHeight float32, nearBottom bool)
}

func isImageExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	default:
		return false
	}
}

func runeSliceToByteOffset(s string, rIdx int) int {
	if rIdx <= 0 {
		return 0
	}
	count := 0
	for i := range s {
		if count == rIdx {
			return i
		}
		count++
	}
	return len(s)
}

func wrapTextAtRunes(src string, start, end int, prefix, suffix string) (next string, selStart, selEnd int) {
	if start > end {
		start, end = end, start
	}
	total := utf8.RuneCountInString(src)
	start = min(max(start, 0), total)
	end = min(max(end, 0), total)
	bStart := runeSliceToByteOffset(src, start)
	bEnd := runeSliceToByteOffset(src, end)
	selected := src[bStart:bEnd]
	next = src[:bStart] + prefix + selected + suffix + src[bEnd:]
	pRunes := utf8.RuneCountInString(prefix)
	if start < end {
		return next, start + pRunes, end + pRunes
	}
	caret := start + pRunes
	return next, caret, caret
}

func prefixLinesAtRunes(src string, start, end int, prefix string) (next string, caret int) {
	if start > end {
		start, end = end, start
	}
	total := utf8.RuneCountInString(src)
	start = min(max(start, 0), total)
	end = min(max(end, 0), total)
	bStart := runeSliceToByteOffset(src, start)
	bEnd := runeSliceToByteOffset(src, end)
	lineStart := strings.LastIndexByte(src[:bStart], '\n') + 1
	pRunes := utf8.RuneCountInString(prefix)
	if start == end {
		next = src[:lineStart] + prefix + src[lineStart:]
		return next, start + pRunes
	}
	block := src[lineStart:bEnd]
	lines := strings.Split(block, "\n")
	added := 0
	for i, ln := range lines {
		if strings.TrimSpace(ln) != "" || len(lines) == 1 {
			lines[i] = prefix + ln
			added += pRunes
		}
	}
	replaced := strings.Join(lines, "\n")
	next = src[:lineStart] + replaced + src[bEnd:]
	return next, end + added
}

func editorSelectionRange(st *editorSyncState, src string) (int, int) {
	if ed := st.field.GetEditor(); ed != nil {
		sel := ed.Selection()
		return sel.Start, sel.End
	}
	total := utf8.RuneCountInString(src)
	return total, total
}

func ensureFieldEditor(st *editorSyncState) *text.Editor {
	ed := st.field.GetEditor()
	if ed == nil {
		_ = st.field.Text()
		ed = st.field.GetEditor()
	}
	return ed
}

func commonPrefixLen(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	for i > 0 && ((i < len(a) && !utf8.RuneStart(a[i])) || (i < len(b) && !utf8.RuneStart(b[i]))) {
		i--
	}
	return i
}

func commonSuffixLen(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for i < n && a[len(a)-1-i] == b[len(b)-1-i] {
		i++
	}
	for i > 0 && !utf8.RuneStart(a[len(a)-i]) {
		i--
	}
	return i
}

func commitEditorText(st *editorSyncState, dst *string, next string, selStart, selEnd int) {
	ed := ensureFieldEditor(st)
	if ed == nil {
		*dst = next
		st.field.SetText(next)
		st.field.Select(selStart, selEnd)
		st.lastSrc = next
		return
	}
	old := ed.String()
	prefix := commonPrefixLen(old, next)
	suffix := commonSuffixLen(old[prefix:], next[prefix:])
	start := ed.RuneIndex(prefix)
	end := ed.RuneIndex(len(old) - suffix)
	inserted := next[prefix : len(next)-suffix]
	after := text.Range{Start: selStart, End: selEnd}
	ed.BreakUndoGroup()
	err := ed.ReplaceRangesWith(
		[]text.Replacement{{Range: text.Range{Start: start, End: end}, Text: inserted}},
		text.ReplaceRangesOptions{AfterSelection: &after},
	)
	if err != nil {
		ed.SetSelection(text.Range{Start: start, End: end})
		ed.Insert(inserted)
		ed.SetSelection(after)
	}
	ed.BreakUndoGroup()
	cur := ed.String()
	*dst = cur
	st.lastSrc = cur
}

func pasteSnippetAtCaret(st *editorSyncState, dst *string, snippet string) {
	ed := ensureFieldEditor(st)
	if ed == nil {
		appendTextileSnippet(dst, snippet)
		st.field.SetText(*dst)
		st.field.Select(len(*dst), len(*dst))
		st.lastSrc = *dst
		return
	}
	ed.Paste(snippet)
	cur := ed.String()
	*dst = cur
	st.lastSrc = cur
}

func applyEditorInlineWrap(st *editorSyncState, dst *string, prefix, suffix string) {
	src := *dst
	if ed := st.field.GetEditor(); ed != nil {
		src = ed.String()
	}
	s, e := editorSelectionRange(st, src)
	next, ns, ne := wrapTextAtRunes(src, s, e, prefix, suffix)
	commitEditorText(st, dst, next, ns, ne)
}

func applyEditorLinePrefix(st *editorSyncState, dst *string, prefix string) {
	src := *dst
	if ed := st.field.GetEditor(); ed != nil {
		src = ed.String()
	}
	s, e := editorSelectionRange(st, src)
	next, caret := prefixLinesAtRunes(src, s, e, prefix)
	commitEditorText(st, dst, next, caret, caret)
}

func applyEditorCodeBlock(st *editorSyncState, dst *string) {
	src := *dst
	if ed := st.field.GetEditor(); ed != nil {
		src = ed.String()
	}
	s, e := editorSelectionRange(st, src)
	next, ns, ne := wrapTextAtRunes(src, s, e, "<pre><code class=\"text\">\n", "\n</code></pre>")
	commitEditorText(st, dst, next, ns, ne)
}

func appendTextileSnippet(dst *string, snippet string) {
	if strings.TrimSpace(*dst) == "" {
		*dst = snippet
		return
	}
	if strings.HasSuffix(*dst, "\n") {
		*dst += snippet
	} else {
		*dst += "\n" + snippet
	}
}

func syncFieldWithText(st *editorSyncState, dst *string) {
	if st.boundPtr != dst || *dst != st.lastSrc {
		st.field.SetText(*dst)
		if ed := st.field.GetEditor(); ed != nil {
			ed.ClearHistory()
		}
		st.previewText = *dst
		st.pendingText = *dst
		st.previewDue = time.Time{}
		st.boundPtr = dst
		st.lastSrc = *dst
		return
	}
	if cur := st.field.Text(); cur != *dst {
		*dst = cur
		st.lastSrc = cur
	}
}

func (m *model) richEditor(cfg richEditorConfig) {
	if *cfg.Mode != "preview" && *cfg.Mode != "split" {
		*cfg.Mode = "edit"
	}
	defaultH := cfg.Height
	if defaultH <= 0 {
		defaultH = 120
	}
	h := defaultH
	if m.editorHeights != nil {
		if saved, ok := m.editorHeights[cfg.ID]; ok && saved > 0 {
			h = saved
		}
	}
	h = min(max(h, minEditorHeight), maxEditorHeight)

	st := m.editorSyncState(cfg.ID)
	if st.owner != cfg.State {
		st.previewDocs = nil
		st.initialized = false
		st.anchorValid = false
		st.anchorRaw = ""
		st.owner = cfg.State
	}
	syncFieldWithText(st, cfg.Text)

	v.Column().FillWidth().Border(1, theme.Border).Radius(7).Background(theme.White).Gap(0).Children(func() {
		// 工具栏：编辑 / 预览 / 编辑+预览 + 常用 Textile 按钮（流式折行防溢出）
		v.Flow().FillWidth().Background(theme.Faint).PadX(8).PadY(5).Gap(4).Children(func() {
			for _, tab := range []struct {
				mode, text, label string
			}{
				{"edit", "编辑", "编辑模式 " + cfg.ID},
				{"preview", "预览", "预览模式 " + cfg.ID},
				{"split", "编辑+预览", "分栏模式 " + cfg.ID},
			} {
				b := components.LabelButton(tab.text, tab.label).Height(26).PadX(8)
				if *cfg.Mode == tab.mode {
					b = b.Primary()
				} else {
					b = b.Outline()
				}
				if components.Hand(b).Clicked() {
					*cfg.Mode = tab.mode
				}
			}

			v.Row().Width(6).Shrink(0)
			for _, tool := range []struct {
				key, tip, kind, prefix, suffix string
			}{
				{"B", "粗体", "wrap", "*", "*"},
				{"I", "斜体", "wrap", "_", "_"},
				{"U", "下划线", "wrap", "+", "+"},
				{"S", "删除线", "wrap", "-", "-"},
				{"C", "行内代码", "wrap", "@", "@"},
				{"H1", "一级标题", "line", "h1. ", ""},
				{"H2", "二级标题", "line", "h2. ", ""},
				{"H3", "三级标题", "line", "h3. ", ""},
				{"•", "无序列表", "line", "* ", ""},
				{"1.", "有序列表", "line", "# ", ""},
				{"”", "引用", "line", "bq. ", ""},
				{"表", "表格", "table", "", ""},
				{"pre", "代码块", "code", "", ""},
				{"图", "图片", "wrap", "!", "!"},
			} {
				btn := components.LabelButton(tool.key, "工具 "+tool.key+" "+cfg.ID).Outline().Height(26).PadX(8).Tooltip(tool.tip)
				if components.Hand(btn).Clicked() {
					if *cfg.Mode == "preview" {
						*cfg.Mode = "edit"
					}
					switch tool.kind {
					case "wrap":
						applyEditorInlineWrap(st, cfg.Text, tool.prefix, tool.suffix)
					case "line":
						applyEditorLinePrefix(st, cfg.Text, tool.prefix)
					case "code":
						applyEditorCodeBlock(st, cfg.Text)
					case "table":
						m.openTableModal(cfg.ID, cfg.Text, st)
					}
				}
			}
		})
		v.Divider()

		onPaste := func(string) bool {
			if cfg.OnPasteFiles != nil {
				if paths, err := app.ClipboardFiles(); err == nil && len(paths) > 0 {
					var valid []string
					for _, p := range paths {
						if info, statErr := os.Stat(p); statErr == nil && !info.IsDir() {
							valid = append(valid, p)
						}
					}
					if len(valid) > 0 {
						cfg.OnPasteFiles(valid)
						snippets := make([]string, 0, len(valid))
						for _, p := range valid {
							name := filepath.Base(p)
							if isImageExt(name) {
								snippets = append(snippets, "!"+name+"!")
							} else {
								snippets = append(snippets, "attachment:"+name)
							}
						}
						pasteSnippetAtCaret(st, cfg.Text, strings.Join(snippets, "\n"))
						return true
					}
				}
			}
			if cfg.OnPasteImage != nil && app.HasClipboardImage() {
				if data, err := app.ClipboardImagePNG(); err == nil && len(data) > 0 {
					m.pasteSeq++
					name := fmt.Sprintf("clipboard-%s-%d.png", time.Now().Format("20060102150405"), m.pasteSeq)
					cfg.OnPasteImage(name, data)
					pasteSnippetAtCaret(st, cfg.Text, "!"+name+"!")
					return true
				}
			}
			return false
		}

		renderPreview := func(fill bool) v.Box {
			clear(st.previewDocs)
			st.previewDocs = st.previewDocs[:0]
			src := *cfg.Text
			if fill || len(src) < 4096 || st.previewText == "" {
				st.previewText, st.pendingText = src, src
			} else if st.previewText != src {
				if st.pendingText != src {
					st.pendingText = src
					st.previewDue = time.Now().Add(120 * time.Millisecond)
				}
				if wait := time.Until(st.previewDue); wait > 0 {
					v.Canvas().RequestFrameIn(wait)
				} else {
					st.previewText = src
				}
			}

			previewCtx := cfg.Ctx
			previewCtx.onDoc = func(d *richDocument) {
				if d != nil {
					st.previewDocs = append(st.previewDocs, d)
				}
			}
			box := v.Scroll().Height(h).AlwaysScrollbars().Background(theme.White).Pad(10).Draw(func(d *v.DrawContext) {
				if cfg.State != nil && d.Rect.Width > 0 {
					cfg.State.contentWidth = d.Rect.Width - 20
				}
			})
			if fill {
				box = box.FillWidth()
			} else {
				box = box.Basis(0).Grow(1)
			}
			box.Children(func() {
				v.Column().FillWidth().Draw(func(d *v.DrawContext) {
					st.previewOriginY = d.Rect.Y
					st.previewOriginSet = true
				}).Children(func() {
					if strings.TrimSpace(*cfg.Text) == "" {
						components.Small("无预览")
						return
					}
					m.rich(cfg.State, "编辑器预览-"+cfg.ID, st.previewText, previewCtx, cfg.Attachments)
				})
			})
			return box
		}

		switch *cfg.Mode {
		case "preview":
			renderPreview(true)
		case "split":
			var previewScroll v.Box
			v.Row().FillWidth().Height(h).Gap(0).Children(func() {
				v.Column().Basis(0).Grow(1).Height(h).Children(func() {
					v.TextArea(&st.field, cfg.FieldLabel, cfg.Placeholder).FillWidth().Height(h).OnPaste(onPaste)
					syncFieldWithText(st, cfg.Text)
				})
				v.Row().Width(1).Height(h).Shrink(0).Background(theme.Border)
				previewScroll = renderPreview(false)
			})
			if st.previewText == *cfg.Text {
				m.syncSplitScroll(st, *cfg.Text, previewScroll, st.previewDocs)
			}
		default:
			v.TextArea(&st.field, cfg.FieldLabel, cfg.Placeholder).FillWidth().Height(h).OnPaste(onPaste)
			syncFieldWithText(st, cfg.Text)
		}

		// 底部紧凑高度调整栏（右下角拖动角标调节高度，编辑/预览严格等高）
		v.Divider()
		pageBounds := v.PageBounds()
		v.Row().FillWidth().Height(12).Background(theme.Faint).Items(v.Center).PadX(4).Children(func() {
			v.Spacer()
			resizing := m.editorResizeID == cfg.ID
			handlers := &v.Handlers{
				Pointer: func(event gfx.PointerEvent) gfx.EventResult {
					switch event.Kind {
					case gfx.PointerDown:
						if event.Button != gfx.PointerButtonPrimary {
							return gfx.EventResult{}
						}
						m.editorResizeID = cfg.ID
						m.editorResizeStartY = event.Y
						m.editorResizeStartH = h
						m.editorResizeAuto = false
						m.editorResizeLastStep = time.Now()
						return gfx.EventResult{Handled: true, Repaint: true}
					case gfx.PointerMove:
						if m.editorResizeID != cfg.ID {
							return gfx.EventResult{}
						}
						if m.editorHeights == nil {
							m.editorHeights = make(map[string]float32)
						}
						next := min(max(m.editorResizeStartH+(event.Y-m.editorResizeStartY), minEditorHeight), maxEditorHeight)
						m.editorHeights[cfg.ID] = next
						nearBottom := pageBounds.Height > 0 && event.Y >= pageBounds.Y+pageBounds.Height-110 && event.Y >= m.editorResizeStartY
						m.editorResizeAuto = nearBottom && next < maxEditorHeight
						if cfg.OnResize != nil && (next > h || nearBottom) {
							cfg.OnResize(next, nearBottom)
						}
						return gfx.EventResult{Handled: true, Repaint: true}
					case gfx.PointerUp:
						if m.editorResizeID != cfg.ID {
							return gfx.EventResult{}
						}
						m.editorResizeID = ""
						m.editorResizeAuto = false
						return gfx.EventResult{Handled: true, Repaint: true}
					}
					return gfx.EventResult{}
				},
			}
			handle := v.Control("调整高度 "+cfg.ID, handlers).Size(24, 12).Shrink(0)
			handle = handle.HitWith(handle.N().ID, "调整高度 "+cfg.ID, gfx.HitOptions{
				Role:   gfx.RoleButton,
				Cursor: gfx.PointerCursorResizeVertical,
			}).Draw(func(d *v.DrawContext) {
				if resizing && m.editorResizeAuto && h < maxEditorHeight {
					now := time.Now()
					if now.Sub(m.editorResizeLastStep) >= 30*time.Millisecond {
						m.editorResizeLastStep = now
						if m.editorHeights == nil {
							m.editorHeights = make(map[string]float32)
						}
						next := min(h+16, maxEditorHeight)
						added := next - h
						if added > 0 {
							m.editorHeights[cfg.ID] = next
							m.editorResizeStartH += added
							if cfg.OnResize != nil {
								cfg.OnResize(next, true)
							}
						}
						if next >= maxEditorHeight {
							m.editorResizeAuto = false
						}
					}
					d.Canvas.RequestFrameIn(32 * time.Millisecond)
				}
				gripColor := theme.InkMuted
				if resizing {
					gripColor = theme.Accent
				}
				d.Canvas.DrawIcon(gfx.Icon{
					ViewBox: 24,
					Stroke:  2.2,
					Cap:     gfx.CapRound,
					Commands: []gfx.PathCommand{
						gfx.MoveTo(18, 6), gfx.LineTo(6, 18),
						gfx.MoveTo(18, 12), gfx.LineTo(12, 18),
					},
				}, gfx.Rect{X: d.Rect.X + 6, Y: d.Rect.Y, Width: 12, Height: 12}, gripColor)
			})
		})
	})
}
