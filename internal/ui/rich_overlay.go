package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	r "reddesk/internal/redmine"
	"reddesk/internal/ui/theme"
)

type richColorSpan struct {
	text  string
	color gfx.Color
	bold  bool
}

var cssNamedColors = map[string]gfx.Color{
	"red":       gfx.RGB(220, 38, 38),
	"crimson":   gfx.RGB(220, 20, 60),
	"darkred":   gfx.RGB(139, 0, 0),
	"maroon":    gfx.RGB(128, 0, 0),
	"tomato":    gfx.RGB(234, 88, 12),
	"coral":     gfx.RGB(249, 115, 22),
	"orange":    gfx.RGB(234, 88, 12),
	"gold":      gfx.RGB(202, 138, 4),
	"yellow":    gfx.RGB(161, 98, 7),
	"green":     gfx.RGB(22, 163, 74),
	"darkgreen": gfx.RGB(21, 128, 61),
	"olive":     gfx.RGB(101, 163, 13),
	"teal":      gfx.RGB(13, 148, 136),
	"cyan":      gfx.RGB(8, 145, 178),
	"blue":      gfx.RGB(37, 99, 235),
	"darkblue":  gfx.RGB(29, 78, 216),
	"steelblue": gfx.RGB(70, 130, 180),
	"navy":      gfx.RGB(30, 58, 138),
	"indigo":    gfx.RGB(79, 70, 229),
	"purple":    gfx.RGB(126, 34, 206),
	"violet":    gfx.RGB(124, 58, 237),
	"magenta":   gfx.RGB(192, 38, 211),
	"pink":      gfx.RGB(219, 39, 119),
	"brown":     gfx.RGB(146, 64, 14),
	"gray":      gfx.RGB(100, 116, 139),
	"grey":      gfx.RGB(100, 116, 139),
	"darkgray":  gfx.RGB(71, 85, 105),
	"darkgrey":  gfx.RGB(71, 85, 105),
	"lightgray": gfx.RGB(148, 163, 184),
	"lightgrey": gfx.RGB(148, 163, 184),
	"black":     gfx.RGB(15, 23, 42),
	"white":     gfx.RGB(255, 255, 255),
}

func parseTextileColor(rawStyle string) (gfx.Color, bool) {
	return parseCellStyleValue(rawStyle, "color")
}

func extractColorSpans(src string) []richColorSpan {
	if !strings.Contains(src, "%{") {
		return nil
	}
	var out []richColorSpan
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	preDepth := 0
	for _, line := range lines {
		opens := len(htmlPreOpen.FindAllStringIndex(line, -1))
		closes := len(htmlPreClose.FindAllStringIndex(line, -1))
		if preDepth > 0 || opens > 0 {
			preDepth += opens - closes
			if preDepth < 0 {
				preDepth = 0
			}
			continue
		}
		matches := textileSpan.FindAllStringSubmatchIndex(line, -1)
		for _, m := range matches {
			styleStr := line[m[2]:m[3]]
			textStr := line[m[4]:m[5]]
			if strings.TrimSpace(textStr) == "" {
				continue
			}
			c, ok := parseTextileColor(styleStr)
			if !ok {
				continue
			}
			isBold := m[0] > 0 && m[1] < len(line) && line[m[0]-1] == '*' && line[m[1]] == '*'
			out = append(out, richColorSpan{text: textStr, color: c, bold: isBold})
		}
	}
	return out
}

func extractUnderlineSpans(src string) []string {
	if !strings.Contains(src, "+") {
		return nil
	}
	var out []string
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	preDepth := 0
	for _, line := range lines {
		opens := len(htmlPreOpen.FindAllStringIndex(line, -1))
		closes := len(htmlPreClose.FindAllStringIndex(line, -1))
		if preDepth > 0 || opens > 0 {
			preDepth += opens - closes
			if preDepth < 0 {
				preDepth = 0
			}
			continue
		}
		for _, m := range textileUnder.FindAllStringSubmatch(line, -1) {
			txt := strings.TrimSpace(m[2])
			if txt != "" {
				out = append(out, txt)
			}
		}
	}
	return out
}

func parseIssueIDFromURL(dest string) (int, bool) {
	if m := issueLinkPath.FindStringSubmatch(dest); m != nil {
		id, err := strconv.Atoi(m[1])
		if err == nil && id > 0 {
			return id, true
		}
	}
	return 0, false
}

func formatIssueTooltip(id int, refs map[int]r.IssueBrief) string {
	b, ok := refs[id]
	if !ok {
		return fmt.Sprintf("工单 #%d", id)
	}
	var head []string
	if strings.TrimSpace(b.Tracker) != "" {
		head = append(head, fmt.Sprintf("[%s] #%d", b.Tracker, id))
	} else {
		head = append(head, fmt.Sprintf("#%d", id))
	}
	if strings.TrimSpace(b.Status) != "" {
		head = append(head, b.Status)
	}
	if strings.TrimSpace(b.Priority) != "" {
		head = append(head, b.Priority)
	}
	if strings.TrimSpace(b.Assignee) != "" {
		head = append(head, b.Assignee)
	}
	if b.Progress > 0 || b.Status != "" {
		head = append(head, fmt.Sprintf("%d%%", min(max(b.Progress, 0), 100)))
	}
	line1 := strings.Join(head, " · ")
	if strings.TrimSpace(b.Subject) != "" {
		return line1 + "\n" + b.Subject
	}
	return line1
}

func extractDimmedLinkLabels(src string, ctx richContext) []string {
	if !strings.Contains(src, "#") || len(ctx.issueRefs) == 0 {
		return nil
	}
	base := strings.TrimRight(strings.TrimSpace(ctx.baseURL), "/")
	var labels []string
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	preDepth := 0
	for _, line := range lines {
		opens := len(htmlPreOpen.FindAllStringIndex(line, -1))
		closes := len(htmlPreClose.FindAllStringIndex(line, -1))
		if preDepth > 0 || opens > 0 {
			preDepth += opens - closes
			if preDepth < 0 {
				preDepth = 0
			}
			continue
		}
		for i := 0; i < len(line); {
			if hashes, id, anchor, next, ok := consumeIssueRef(line, i); ok {
				if brief, exists := ctx.issueRefs[id]; exists && (brief.Closed || r.IsDimmedIssueStatus(brief.Status, false, "")) {
					mdLink := formatIssueRefLink(hashes, id, anchor, line[:i], base, ctx)
					mdLink = strings.TrimPrefix(strings.TrimSuffix(mdLink, "~~"), "~~")
					if strings.HasPrefix(mdLink, "[") {
						if closeBr := findClosingBracket(mdLink, 0); closeBr > 1 {
							lbl := strings.NewReplacer(`\[`, "[", `\]`, "]").Replace(mdLink[1:closeBr])
							labels = append(labels, lbl)
						}
					}
				}
				i = next
				continue
			}
			i++
		}
	}
	return labels
}

func spansOverlap(aStart, aEnd, bStart, bEnd int) bool {
	if bStart > bEnd {
		bStart, bEnd = bEnd, bStart
	}
	if bStart == bEnd {
		return false
	}
	return aStart < bEnd && bStart < aEnd
}

type overlayKind uint8

const (
	overlayUnderline overlayKind = iota
	overlayDimmed
	overlayColor
	overlayMention
)

type overlayLayoutKey struct {
	width     float32
	height    float32
	docHeight float32
	ctxKey    string
	rawSrc    string
}

type cachedOverlayItem struct {
	kind   overlayKind
	pos    int
	end    int
	relX   float32
	relY   float32
	width  float32
	height float32
	text   string
	color  gfx.Color
	bold   bool
}

func buildRichOverlays(d *v.DrawContext, doc *richDocument, plain string) []cachedOverlayItem {
	var items []cachedOverlayItem

	// 0. Textile +下划线+ 下划线
	if len(doc.underlineSpans) > 0 {
		searchFrom := 0
		for _, tok := range doc.underlineSpans {
			if tok == "" || searchFrom >= len(plain) {
				continue
			}
			rel := strings.Index(plain[searchFrom:], tok)
			if rel < 0 {
				continue
			}
			pos := searchFrom + rel
			end := pos + len(tok)
			searchFrom = end
			for segStart := pos; segStart < end; {
				r0, ok := doc.CaretAt(segStart)
				if !ok {
					break
				}
				segEnd := segStart
				lastR := r0
				for segEnd < end {
					_, sz := utf8DecodeFirst(plain[segEnd:end])
					next := segEnd + sz
					rn, okN := doc.CaretAt(next)
					if !okN || math.Abs(float64(rn.Y-r0.Y)) > 1.5 {
						break
					}
					lastR = rn
					segEnd = next
				}
				if segEnd == segStart {
					_, sz := utf8DecodeFirst(plain[segStart:end])
					segStart += sz
					continue
				}
				w := lastR.X - r0.X
				if w > 0.5 {
					items = append(items, cachedOverlayItem{
						kind:   overlayUnderline,
						pos:    pos,
						end:    end,
						relX:   r0.X - d.Rect.X,
						relY:   r0.Y - d.Rect.Y,
						width:  w,
						height: r0.Height,
					})
				}
				segStart = segEnd
			}
		}
	}

	// 1. 已关闭/已验证/已拒绝的任务快链置灰遮罩（底层已有删除线）
	if len(doc.dimmedSpans) > 0 {
		searchFrom := 0
		for _, lbl := range doc.dimmedSpans {
			if lbl == "" || searchFrom >= len(plain) {
				continue
			}
			rel := strings.Index(plain[searchFrom:], lbl)
			if rel < 0 {
				continue
			}
			pos := searchFrom + rel
			end := pos + len(lbl)
			searchFrom = end
			for segStart := pos; segStart < end; {
				r0, ok := doc.CaretAt(segStart)
				if !ok {
					break
				}
				segEnd := segStart
				lastR := r0
				for segEnd < end {
					_, sz := utf8DecodeFirst(plain[segEnd:end])
					next := segEnd + sz
					rn, okN := doc.CaretAt(next)
					if !okN || math.Abs(float64(rn.Y-r0.Y)) > 1.5 {
						break
					}
					lastR = rn
					segEnd = next
				}
				if segEnd == segStart {
					_, sz := utf8DecodeFirst(plain[segStart:end])
					segStart += sz
					continue
				}
				w := lastR.X - r0.X
				if w > 0.5 {
					items = append(items, cachedOverlayItem{
						kind:   overlayDimmed,
						pos:    pos,
						end:    end,
						relX:   r0.X - d.Rect.X,
						relY:   r0.Y - d.Rect.Y,
						width:  w,
						height: r0.Height,
					})
				}
				segStart = segEnd
			}
		}
	}

	// 2. Textile %{color:...}text% 彩色文本
	if len(doc.colorSpans) > 0 {
		searchFrom := 0
		for _, sp := range doc.colorSpans {
			if sp.text == "" || searchFrom >= len(plain) {
				continue
			}
			rel := strings.Index(plain[searchFrom:], sp.text)
			if rel < 0 {
				continue
			}
			pos := searchFrom + rel
			end := pos + len(sp.text)
			searchFrom = end
			weight := gfx.WeightRegular
			if sp.bold {
				weight = gfx.WeightBold
			}
			style := gfx.TextStyle{Size: 15, Weight: weight, Color: sp.color}
			for segStart := pos; segStart < end; {
				r0, ok := doc.CaretAt(segStart)
				if !ok {
					break
				}
				segEnd := segStart
				lastR := r0
				for segEnd < end {
					_, sz := utf8DecodeFirst(plain[segEnd:end])
					next := segEnd + sz
					rn, okN := doc.CaretAt(next)
					if !okN || math.Abs(float64(rn.Y-r0.Y)) > 1.5 {
						break
					}
					lastR = rn
					segEnd = next
				}
				if segEnd == segStart {
					_, sz := utf8DecodeFirst(plain[segStart:end])
					segStart += sz
					continue
				}
				frag := plain[segStart:segEnd]
				w := max(lastR.X-r0.X, d.Canvas.TextWidthStyle(frag, style))
				if w > 0.5 {
					items = append(items, cachedOverlayItem{
						kind:   overlayColor,
						pos:    pos,
						end:    end,
						relX:   r0.X - d.Rect.X,
						relY:   r0.Y - d.Rect.Y,
						width:  w,
						height: r0.Height,
						text:   frag,
						color:  sp.color,
						bold:   sp.bold,
					})
				}
				segStart = segEnd
			}
		}
	}

	// 3. @username 艾特员工标签
	if len(doc.mentionSpans) > 0 {
		searchFrom := 0
		mStyle := gfx.TextStyle{Size: 15, Weight: gfx.WeightSemibold, Color: theme.Accent}
		for _, tok := range doc.mentionSpans {
			if tok == "" || searchFrom >= len(plain) {
				continue
			}
			rel := strings.Index(plain[searchFrom:], tok)
			if rel < 0 {
				continue
			}
			pos := searchFrom + rel
			end := pos + len(tok)
			searchFrom = end
			r0, ok0 := doc.CaretAt(pos)
			r1, ok1 := doc.CaretAt(end)
			if !ok0 || !ok1 || math.Abs(float64(r1.Y-r0.Y)) > 1.5 {
				continue
			}
			w := max(r1.X-r0.X, d.Canvas.TextWidthStyle(tok, mStyle))
			if w > 0.5 {
				items = append(items, cachedOverlayItem{
					kind:   overlayMention,
					pos:    pos,
					end:    end,
					relX:   r0.X - d.Rect.X,
					relY:   r0.Y - d.Rect.Y,
					width:  w,
					height: r0.Height,
					text:   tok,
				})
			}
		}
	}
	return items
}

func paintRichOverlays(d *v.DrawContext, doc *richDocument) {
	if doc == nil {
		return
	}
	if len(doc.underlineSpans) == 0 && len(doc.dimmedSpans) == 0 && len(doc.colorSpans) == 0 && len(doc.mentionSpans) == 0 {
		return
	}
	plain := doc.PlainText()
	if plain == "" {
		return
	}
	key := overlayLayoutKey{
		width:     d.Rect.Width,
		height:    d.Rect.Height,
		docHeight: doc.Height(),
		ctxKey:    doc.ctxKey,
		rawSrc:    doc.rawSrc,
	}
	if !doc.overlayValid || doc.overlayKey != key {
		doc.overlayItems = buildRichOverlays(d, doc, plain)
		doc.overlayKey = key
		doc.overlayValid = true
	}
	if len(doc.overlayItems) == 0 {
		return
	}
	var selS, selE int
	if doc.Selection.Anchor != doc.Selection.Focus {
		selS, selE = doc.Selection.Range([]byte(plain))
	}
	mStyle := gfx.TextStyle{Size: 15, Weight: gfx.WeightSemibold, Color: theme.Accent}
	topLimit := d.Rect.Y
	botLimit := d.Rect.Y + d.Rect.Height
	if d.Frame != nil {
		if vp := d.Frame.GetBounds(); vp.Height > 0 {
			if vp.Y > topLimit {
				topLimit = vp.Y
			}
			if vp.Y+vp.Height < botLimit {
				botLimit = vp.Y + vp.Height
			}
		}
	}
	if botLimit <= topLimit {
		return
	}
	for i := range doc.overlayItems {
		it := &doc.overlayItems[i]
		if spansOverlap(it.pos, it.end, selS, selE) {
			continue
		}
		x := d.Rect.X + it.relX
		y := d.Rect.Y + it.relY
		if y+it.height < topLimit || y > botLimit {
			continue
		}
		switch it.kind {
		case overlayUnderline:
			d.Canvas.Fill(gfx.Rect{X: x, Y: y + it.height - 2, Width: it.width, Height: 1}, d.Theme.Foreground)
		case overlayDimmed:
			d.Canvas.Fill(gfx.Rect{X: x - 1, Y: y, Width: it.width + 2, Height: it.height}, theme.OverlayFade)
		case overlayColor:
			weight := gfx.WeightRegular
			if it.bold {
				weight = gfx.WeightBold
			}
			style := gfx.TextStyle{Size: 15, Weight: weight, Color: it.color}
			rect := gfx.Rect{X: x, Y: y, Width: it.width + 1, Height: it.height}
			d.Canvas.Fill(gfx.Rect{X: rect.X - 0.5, Y: rect.Y, Width: rect.Width + 1, Height: rect.Height}, theme.White)
			d.Canvas.Label(it.text, rect, style)
		case overlayMention:
			pill := gfx.Rect{X: x - 2, Y: y + 1, Width: it.width + 4, Height: max(it.height-2, 18)}
			d.Canvas.Rounded(pill, 4, theme.Blue)
			d.Canvas.Label(it.text, gfx.Rect{X: x, Y: y, Width: it.width + 2, Height: it.height}, mStyle)
		}
	}
}

func paintImageCursorHits(d *v.DrawContext, doc *richDocument) {
	if doc == nil || d.Canvas == nil || (len(doc.images) == 0 && len(doc.localBitMap) == 0) {
		return
	}
	imgs := d.Canvas.Images()
	if len(imgs) == 0 {
		return
	}
	hits := d.Canvas.Hits()
	overlapsLink := func(r gfx.Rect) bool {
		for i := range hits {
			h := &hits[i]
			if _, isLink := doc.LinkIndex(h.ID); !isLink {
				continue
			}
			if r.X < h.Bounds.X+h.Bounds.Width && r.X+r.Width > h.Bounds.X &&
				r.Y < h.Bounds.Y+h.Bounds.Height && r.Y+r.Height > h.Bounds.Y {
				return true
			}
		}
		return false
	}
	// 用归属于当前页面作用域且与控件 ID 无冲突的范围为非链接图片覆写默认箭头光标，
	// 避免 Scope==0 导致 Page.owns(target) 为 false 而吞掉 M4/M5 侧键快捷键。
	scope := doc.controlID.Scope()
	if scope == 0 && d.Node != nil {
		scope = d.Node.ID.Scope()
	}
	baseID := doc.imgHitSeed
	for idx, img := range imgs {
		b := img.Bounds
		if b.Width <= 0 || b.Height <= 0 || img.Bitmap.Width <= 0 {
			continue
		}
		if b.Y+b.Height < d.Rect.Y || b.Y > d.Rect.Y+d.Rect.Height || b.X+b.Width < d.Rect.X || b.X > d.Rect.X+d.Rect.Width {
			continue
		}
		if overlapsLink(b) {
			continue
		}
		hitID := scope.At(int(0x60000000 | ((baseID*64 + uint64(idx)) & 0x0fffffff)))
		d.Canvas.HitWithOptions(hitID, b, "", gfx.HitOptions{
			Role:      gfx.RoleGroup,
			Cursor:    gfx.PointerCursorDefault,
			SkipTab:   true,
			SkipFocus: true,
		})
	}
}

func paintIssueHoverCard(d *v.DrawContext, doc *richDocument) {
	if doc == nil || d.Frame == nil || d.Theme == nil {
		return
	}
	id := doc.hoverLinkID
	vp := d.Frame.GetBounds()
	if vp.Width <= 0 || vp.Height <= 0 {
		return
	}
	b, ok := doc.issueRefs[id]
	var tokens []string
	subject := ""
	if ok {
		if strings.TrimSpace(b.Tracker) != "" {
			tokens = append(tokens, fmt.Sprintf("[%s] #%d", b.Tracker, id))
		} else {
			tokens = append(tokens, fmt.Sprintf("#%d", id))
		}
		if strings.TrimSpace(b.Status) != "" {
			tokens = append(tokens, b.Status)
		}
		if strings.TrimSpace(b.Priority) != "" {
			tokens = append(tokens, b.Priority)
		}
		if strings.TrimSpace(b.Assignee) != "" {
			tokens = append(tokens, b.Assignee)
		}
		if b.Progress > 0 || b.Status != "" {
			tokens = append(tokens, fmt.Sprintf("%d%%", min(max(b.Progress, 0), 100)))
		}
		subject = strings.TrimSpace(b.Subject)
	} else {
		tokens = []string{fmt.Sprintf("工单 #%d", id)}
	}

	const (
		padX   float32 = 12
		padY   float32 = 9
		sepGap float32 = 10
		metaH  float32 = 20
		bodyH  float32 = 19
	)
	maxCardW := min(float32(480), max(vp.Width-24, 180))
	innerMaxW := max(maxCardW-padX*2, 120)

	metaStyle := gfx.TextStyle{Size: 12, Weight: gfx.WeightSemibold, Color: theme.Accent}
	subStyle := gfx.TextStyle{Size: 13, Weight: gfx.WeightRegular, Color: d.Theme.Foreground}
	sepW := d.Canvas.TextWidthStyle("·", gfx.TextStyle{Size: 12, Color: theme.InkMuted})

	// 逐字段流式排版：当前行放不下整个字段时一起换到下一行，绝不拆断单个字段
	type tokenPos struct {
		text string
		x, y float32
		w    float32
		sepX float32
	}
	var placed []tokenPos
	curX, curY := float32(0), float32(0)
	maxLineW := float32(0)
	for idx, tok := range tokens {
		tw := d.Canvas.TextWidthStyle(tok, metaStyle)
		needSep := idx > 0 && curX > 0
		extra := float32(0)
		if needSep {
			extra = sepGap + sepW
		}
		if curX > 0 && curX+extra+tw > innerMaxW {
			curX = 0
			curY += metaH
			needSep = false
			extra = 0
		}
		sepX := float32(-1)
		if needSep {
			sepX = curX + sepGap/2 - sepW/2
		}
		placed = append(placed, tokenPos{text: tok, x: curX + extra, y: curY, w: tw, sepX: sepX})
		curX += extra + tw
		if curX > maxLineW {
			maxLineW = curX
		}
	}
	metaTotalH := curY + metaH

	var subjectLines []string
	if subject != "" {
		subjectLines = d.Canvas.WrapLines(nil, subject, subStyle.Size, subStyle.Weight, innerMaxW, 3)
		for _, ln := range subjectLines {
			if w := d.Canvas.TextWidthStyle(ln, subStyle); w > maxLineW {
				maxLineW = w
			}
		}
	}

	cardW := min(max(maxLineW+padX*2, 120), maxCardW)
	cardH := padY*2 + metaTotalH
	if len(subjectLines) > 0 {
		cardH += 4 + float32(len(subjectLines))*bodyH
	}

	x := doc.hoverAnchor.X
	if x+cardW > vp.X+vp.Width-10 {
		x = vp.X + vp.Width - cardW - 10
	}
	if x < vp.X+10 {
		x = vp.X + 10
	}
	y := doc.hoverAnchor.Y + doc.hoverAnchor.Height + 6
	if y+cardH > vp.Y+vp.Height-10 {
		y = doc.hoverAnchor.Y - cardH - 6
	}
	if y < vp.Y+10 {
		y = vp.Y + 10
	}
	card := gfx.Rect{X: x, Y: y, Width: cardW, Height: cardH}

	d.Canvas.PushLayer(v.TooltipLayer)
	defer d.Canvas.PopLayer()
	d.Canvas.Rounded(gfx.Rect{X: card.X, Y: card.Y + 3, Width: card.Width, Height: card.Height}, 8, theme.Shadow)
	d.Canvas.RoundedBorder(card, 8, 1, theme.Border, theme.White)

	sepStyle := gfx.TextStyle{Size: 12, Color: theme.InkMuted}
	for _, tp := range placed {
		if tp.sepX >= 0 {
			d.Canvas.Label("·", gfx.Rect{X: card.X + padX + tp.sepX, Y: card.Y + padY + tp.y, Width: sepW + 2, Height: metaH}, sepStyle)
		}
		d.Canvas.Label(tp.text, gfx.Rect{X: card.X + padX + tp.x, Y: card.Y + padY + tp.y, Width: tp.w + 2, Height: metaH}, metaStyle)
	}
	sy := card.Y + padY + metaTotalH + 4
	for _, ln := range subjectLines {
		d.Canvas.Label(ln, gfx.Rect{X: card.X + padX, Y: sy, Width: cardW - padX*2, Height: bodyH}, subStyle)
		sy += bodyH
	}
}

func utf8DecodeFirst(s string) (rune, int) {
	if s == "" {
		return 0, 0
	}
	for i := 1; i <= len(s) && i <= 4; i++ {
		if s[0] < 0x80 || i == len(s) || (s[i]&0xC0) != 0x80 {
			return rune(s[0]), i
		}
	}
	return rune(s[0]), 1
}
