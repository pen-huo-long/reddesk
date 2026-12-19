package ui

import (
	"context"
	"math"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	md "github.com/vivaui/viva/ui/markdown"
	r "reddesk/internal/redmine"
)

var (
	heading        = regexp.MustCompile(`^h([1-6])\. +`)
	textileImage   = regexp.MustCompile(`(?i)!(?:(?:[<>=]|\{[^{}!]*\}|\([^()!]*\)|\[[^\[\]!]*\]|\s)+\.?\s*)?((?:[^!\n]+\.(?:png|jpe?g|gif|mp4|mov|webm|mkv|avi|m4v)|[^!\s]*/attachments/(?:download/|thumbnail/)?[0-9]+)(?:\?[^!\s]*)?)(?:\([^!]*\))?\s*!(?::https?://[^\s]+)?`)
	attachmentPath = regexp.MustCompile(`(?:^|/)attachments/(?:download/|thumbnail/)?([0-9]+)(?:/[^/]*)?$`)
	textileCode    = regexp.MustCompile(`@([^@\n]+)@`)
	textileBold    = regexp.MustCompile(`(^|[[:space:]])\*([^*\n]+)\*([[:space:]]|$)`)
	textileLink    = regexp.MustCompile(`"([^"]+)":(https?://[^[:space:]]+)`)

	htmlPreOpen   = regexp.MustCompile(`(?is)^<pre(?:\s[^>]*)?>\s*(.*)$`)
	htmlCodeOpen  = regexp.MustCompile(`(?is)^<code(?:\s+([^>]*))?>\s*(.*)$`)
	htmlCodeClass = regexp.MustCompile(`(?i)\bclass\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	htmlPreClose  = regexp.MustCompile(`(?is)(?:</code>\s*)?</pre>\s*$`)
	htmlCodeClose = regexp.MustCompile(`(?is)</code>\s*$`)
)

func codeFence(lines []string) string {
	for _, line := range lines {
		if strings.Contains(line, "```") {
			return "~~~~"
		}
	}
	return "```"
}

func extractCodeLang(attrs string) string {
	m := htmlCodeClass.FindStringSubmatch(attrs)
	if m == nil {
		return ""
	}
	raw := m[1]
	if raw == "" {
		raw = m[2]
	}
	if raw == "" {
		raw = m[3]
	}
	for _, tok := range strings.Fields(raw) {
		tok = strings.TrimPrefix(strings.ToLower(tok), "language-")
		if tok == "" || tok == "syntaxhl" || tok == "code" {
			continue
		}
		return tok
	}
	return ""
}

func formatCodeBlock(lang string, lines []string) []string {
	fence := codeFence(lines)
	out := make([]string, 0, len(lines)+2)
	out = append(out, fence+lang)
	out = append(out, lines...)
	out = append(out, fence)
	return out
}

// Translate common Redmine Textile blocks without touching fenced examples.
func markup(src string) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	fence := ""
	inPre := false
	preLang := ""
	var preLines []string

	flushPre := func() {
		out = append(out, formatCodeBlock(preLang, preLines)...)
		inPre = false
		preLang = ""
		preLines = nil
	}

	for i, line := range lines {
		t := strings.TrimSpace(line)
		if inPre {
			if htmlPreClose.MatchString(t) {
				rest := strings.TrimRight(htmlPreClose.ReplaceAllString(line, ""), " \t")
				if strings.TrimSpace(rest) != "" {
					preLines = append(preLines, rest)
				}
				flushPre()
				continue
			}
			if len(preLines) == 0 && preLang == "" {
				if cm := htmlCodeOpen.FindStringSubmatch(t); cm != nil {
					preLang = extractCodeLang(cm[1])
					rest := cm[2]
					if htmlCodeClose.MatchString(rest) {
						rest = strings.TrimSpace(htmlCodeClose.ReplaceAllString(rest, ""))
					}
					if rest != "" {
						preLines = append(preLines, rest)
					}
					continue
				}
			}
			if htmlCodeClose.MatchString(t) {
				rest := strings.TrimRight(htmlCodeClose.ReplaceAllString(line, ""), " \t")
				if strings.TrimSpace(rest) != "" {
					preLines = append(preLines, rest)
				}
				continue
			}
			preLines = append(preLines, line)
			continue
		}
		if fence != "" {
			if t == fence {
				fence = ""
			}
			out = append(out, line)
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:3]
			out = append(out, line)
			continue
		}
		if pm := htmlPreOpen.FindStringSubmatch(t); pm != nil {
			inPre = true
			preLang = ""
			preLines = nil
			rest := pm[1]
			if cm := htmlCodeOpen.FindStringSubmatch(rest); cm != nil {
				preLang = extractCodeLang(cm[1])
				rest = cm[2]
			}
			if htmlPreClose.MatchString(rest) {
				rest = strings.TrimRight(htmlPreClose.ReplaceAllString(rest, ""), " \t")
				if strings.TrimSpace(rest) != "" {
					preLines = append(preLines, rest)
				}
				flushPre()
			} else if strings.TrimSpace(rest) != "" {
				preLines = append(preLines, rest)
			}
			continue
		}
		if h := heading.FindStringSubmatch(line); h != nil {
			line = strings.Repeat("#", int(h[1][0]-'0')) + " " + line[len(h[0]):]
		}
		if strings.HasPrefix(line, "bq. ") {
			line = "> " + line[4:]
		}
		if strings.HasPrefix(line, "# ") && ((i > 0 && strings.HasPrefix(lines[i-1], "1. ")) || (i+1 < len(lines) && strings.HasPrefix(lines[i+1], "# "))) {
			line = "1. " + line[2:]
		}
		line = textileImage.ReplaceAllStringFunc(line, func(ref string) string {
			name := textileImage.FindStringSubmatch(ref)[1]
			dest := strings.ReplaceAll(name, " ", "%20")
			if !strings.Contains(name, "/") {
				dest = strings.NewReplacer("#", "%23", "(", "%28", ")", "%29").Replace(dest)
			}
			return "![" + name + "](" + dest + ")"
		})
		line = textileLink.ReplaceAllString(line, "[$1]($2)")
		line = textileCode.ReplaceAllString(line, "`$1`")
		out = append(out, textileBold.ReplaceAllString(line, "$1**$2**$3"))
	}
	if inPre {
		flushPre()
	}
	return strings.Join(out, "\n")
}

type richDocument struct {
	md.State
	images     map[int]bool
	sel        v.TextSelection
	controlID  gfx.ID
	menuOpen   bool
	menuAt     gfx.Rect
	downOnLink bool
	downLink   int
	moved      bool
	press      gfx.Point
}

func (d *richDocument) clearSelection() {
	d.sel.Clear()
	d.Selection = v.TextRange{}
}

func (d *richDocument) selectAll() {
	d.sel.SelectAll(1, func(int) int { return d.TextLen() })
	d.Selection = d.sel.In(0)
}

type reading struct {
	ctx      context.Context
	docs     map[string]*richDocument
	previews map[int]*preview
	slots    chan struct{}
	videoID  int
}

func (m *model) clearOtherSelections(state *tabViewState, keep *richDocument) {
	state.selection = v.TextSelectionState{}
	state.headerSelection = v.TextSelectionState{}
	for _, d := range state.read.docs {
		if d != keep {
			d.clearSelection()
		}
	}
}

func (m *model) activateLink(dest string) {
	if dest == "" {
		return
	}
	if c := m.MediaClient(); c != nil {
		if row, ok := c.ParseLink(dest); ok {
			m.OpenRow(row, true)
			return
		}
	}
	m.openExternal(dest)
}

func (m *model) rich(state *tabViewState, id, src string, attachments []r.Attachment) {
	if state.raw || src == "" {
		body(src)
		return
	}
	doc := state.read.docs[id]
	if doc == nil {
		doc = &richDocument{State: md.State{Source: markup(src), Style: md.Style{Size: 15, LineHeight: 23}}, images: make(map[int]bool)}
		doc.Style.Image = func(dest string) (gfx.Bitmap, bool) {
			if a, ok := inlineImage(dest, m.Base, attachments); ok {
				doc.images[a.ID] = true
				p := m.previewFor(state, a)
				return p.bitmap, p.bitmap.Width > 0
			}
			return gfx.Bitmap{}, false
		}
		at := func(pt gfx.Point) (v.TextPoint, bool) {
			off, ok := doc.OffsetAt(pt)
			if !ok {
				return v.TextPoint{}, false
			}
			return v.TextPoint{Surface: 0, Offset: off}, true
		}
		textOf := func(int) string { return doc.PlainText() }
		doc.Pointer = func(event gfx.PointerEvent) gfx.EventResult {
			switch event.Kind {
			case gfx.PointerDown:
				focusID := doc.controlID
				if focusID.IsZero() {
					if _, isLink := doc.LinkIndex(event.Target); !isLink {
						focusID = event.Target
					}
				}
				if event.Button == gfx.PointerButtonSecondary {
					doc.menuOpen = true
					doc.menuAt = gfx.Rect{X: event.X, Y: event.Y, Width: 1, Height: 1}
					return gfx.EventResult{Handled: true, Repaint: true, Focus: focusID}
				}
				if event.Button != gfx.PointerButtonPrimary {
					return gfx.EventResult{}
				}
				m.clearOtherSelections(state, doc)
				doc.downLink, doc.downOnLink = doc.LinkIndex(event.Target)
				doc.moved = false
				doc.press = gfx.Point{X: event.X, Y: event.Y}
				res := doc.sel.PointerWithText(event, at, textOf)
				doc.Selection = doc.sel.In(0)
				return gfx.EventResult{Handled: true, Repaint: res.Changed || true, Focus: focusID}
			case gfx.PointerMove:
				if !doc.sel.Dragging() {
					return gfx.EventResult{}
				}
				if math.Abs(float64(event.X-doc.press.X)) >= 3 || math.Abs(float64(event.Y-doc.press.Y)) >= 3 {
					doc.moved = true
				}
				res := doc.sel.PointerWithText(event, at, textOf)
				doc.Selection = doc.sel.In(0)
				return gfx.EventResult{Handled: res.Handled, Repaint: res.Changed}
			case gfx.PointerUp:
				if !doc.sel.Dragging() {
					return gfx.EventResult{}
				}
				res := doc.sel.PointerWithText(event, at, textOf)
				doc.Selection = doc.sel.In(0)
				if doc.downOnLink && !doc.moved && doc.sel.Empty() {
					m.activateLink(doc.Link(doc.downLink))
				}
				doc.downOnLink = false
				return gfx.EventResult{Handled: res.Handled, Repaint: res.Changed}
			case gfx.PointerExit:
				if !doc.sel.Dragging() {
					return gfx.EventResult{}
				}
				res := doc.sel.PointerWithText(event, at, textOf)
				doc.Selection = doc.sel.In(0)
				doc.downOnLink = false
				return gfx.EventResult{Handled: res.Handled, Repaint: res.Changed}
			}
			return gfx.EventResult{}
		}
		doc.Key = func(event gfx.KeyEvent) gfx.EventResult {
			if event.Release {
				return gfx.EventResult{}
			}
			if event.Key == gfx.KeyEscape && !doc.sel.Empty() {
				doc.clearSelection()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		}
		state.read.docs[id] = doc
	}
	h := max(float32(24), doc.Height())
	imageCount := len(doc.images)
	box := md.View("富文本 "+id, &doc.State).FillWidth().Height(h).Shrink(0)
	box = box.HitWith(box.N().ID, "富文本 "+id, gfx.HitOptions{
		Role:   gfx.RoleGroup,
		Cursor: gfx.PointerCursorText,
	}).DrawOver(func(d *v.DrawContext) {
		doc.controlID = d.Node.ID
		if max(float32(24), doc.Height()) != h || imageCount != len(doc.images) {
			d.Frame.RequestRelayout()
		}
	})
	if box.Shortcut(v.Primary, "c") && !doc.sel.Empty() {
		_ = v.SetClipboardText(doc.SelectedText())
	}
	if box.Shortcut(v.Primary, "a") {
		doc.selectAll()
	}
	v.MenuAt(&doc.menuOpen, doc.menuAt, func(menu *v.MenuItems) {
		if menu.Item("复制").Keys(v.Primary, "c").Disabled(doc.sel.Empty()).Clicked() {
			_ = v.SetClipboardText(doc.SelectedText())
		}
		if menu.Item("全选").Keys(v.Primary, "a").Disabled(doc.TextLen() == 0).Clicked() {
			doc.selectAll()
		}
	})
	if id != "Wiki" {
		for _, a := range attachments {
			if doc.images[a.ID] {
				p := state.read.previews[a.ID]
				if p != nil && !p.busy && p.bitmap.Width == 0 {
					body(a.Filename)
					m.media(state, a)
				}
			}
			if a.Kind() == "video" && a.Filename != "" && (strings.Contains(src, a.Filename) || strings.Contains(src, url.PathEscape(a.Filename))) {
				body(a.Filename)
				m.media(state, a)
			}
		}
	}
}

// Resolve only against the current document. Explicit attachment IDs
// disambiguate repeated filenames and must never fall back to another ID.
func inlineImage(dest, base string, attachments []r.Attachment) (r.Attachment, bool) {
	dest = strings.TrimPrefix(dest, "attachment:")
	u, err := url.Parse(dest)
	if err != nil || u.User != nil {
		return r.Attachment{}, false
	}
	if u.IsAbs() || u.Host != "" {
		instance, err := url.Parse(strings.TrimSpace(base))
		if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, instance.Host) {
			return r.Attachment{}, false
		}
	}
	name := path.Base(u.Path)
	trimmed := strings.TrimPrefix(name, ".")
	id := 0
	if match := attachmentPath.FindStringSubmatch(u.Path); match != nil {
		id, err = strconv.Atoi(match[1])
		if err != nil || id <= 0 {
			return r.Attachment{}, false
		}
	}
	for i := len(attachments) - 1; i >= 0; i-- {
		a := attachments[i]
		if a.ID <= 0 || a.Kind() != "image" {
			continue
		}
		if id == a.ID || (id == 0 && (strings.EqualFold(name, a.Filename) || (trimmed != name && strings.EqualFold(trimmed, a.Filename)))) {
			return a, true
		}
	}
	return r.Attachment{}, false
}
