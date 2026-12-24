package ui

import (
	"fmt"
	"strings"

	v "github.com/vivaui/viva/ui"
	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

type richSegKind uint8

const (
	segText richSegKind = iota
	segTable
	segTOC
	segCollapse
	segHeading
)

type tocHeading struct {
	index  int
	level  int
	title  string
	anchor string
}

type richSegment struct {
	kind           richSegKind
	text           string
	tableRows      [][]tableCell
	tableColAvailW float32
	tableColWidths []float32
	tableTotalW    float32
	tocAlign       string
	collapseTitle  string
	collapseBody   string
	headingIdx     int
	headingLevel   int
	headingAnchor  string
}

func cleanHeadingTitle(raw string) string {
	s := strings.TrimSpace(raw)
	s = textileLink.ReplaceAllStringFunc(s, func(m string) string {
		sm := textileLink.FindStringSubmatch(m)
		if sm != nil {
			return sm[1]
		}
		return m
	})
	s = textileImage.ReplaceAllString(s, "")
	s = textileSpan.ReplaceAllString(s, "$2")
	s = strings.NewReplacer("*", "", "_", "", "@", "", "+", "").Replace(s)
	return strings.TrimSpace(s)
}

func normalizeAnchor(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer(" ", "-", "_", "-", "　", "-", ".", "", "/", "-", "\\", "-").Replace(s)
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return strings.Trim(s, "-")
}

func lookupHeadingAnchorIndex(anchors map[string]int, target string) (int, bool) {
	if len(anchors) == 0 {
		return -1, false
	}
	norm := normalizeAnchor(target)
	if idx, ok := anchors[norm]; ok {
		return idx, true
	}
	for k, idx := range anchors {
		if k != "" && norm != "" && (strings.Contains(k, norm) || strings.Contains(norm, k)) {
			return idx, true
		}
	}
	return -1, false
}

func parseHeadingLine(line string) (level int, title, anchor string, ok bool) {
	hm := heading.FindStringSubmatch(line)
	if hm == nil {
		return 0, "", "", false
	}
	lvl := int(hm[1][0] - '0')
	rawTitle := strings.TrimSpace(line[len(hm[0]):])
	// 剥离标题中 "文本":https://... 的 URL 部分
	for {
		idx := strings.Index(rawTitle, "\":http")
		if idx < 0 {
			break
		}
		startQ := strings.LastIndexByte(rawTitle[:idx], '"')
		if startQ < 0 {
			break
		}
		_, end := scanURL(rawTitle, idx+2)
		label := rawTitle[startQ+1 : idx]
		rawTitle = rawTitle[:startQ] + label + rawTitle[end:]
	}
	t := cleanHeadingTitle(rawTitle)
	if t == "" {
		return 0, "", "", false
	}
	return lvl, t, normalizeAnchor(t), true
}

func extractHeadings(src string) []tocHeading {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var out []tocHeading
	preDepth := 0
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		opens := len(htmlPreOpen.FindAllStringIndex(line, -1))
		closes := len(htmlPreClose.FindAllStringIndex(line, -1))
		if preDepth > 0 || opens > 0 {
			preDepth += opens - closes
			if preDepth < 0 {
				preDepth = 0
			}
			continue
		}
		if collapseOpen.MatchString(strings.TrimSpace(line)) {
			j := i + 1
			foundEnd := false
			for j < len(lines) {
				if strings.TrimSpace(lines[j]) == "}}" {
					foundEnd = true
					break
				}
				j++
			}
			if foundEnd {
				i = j
				continue
			}
		}
		if lvl, title, anchor, ok := parseHeadingLine(line); ok {
			out = append(out, tocHeading{index: len(out), level: lvl, title: title, anchor: anchor})
		}
	}
	return out
}

func splitRichSegments(src string, allowMarkdown bool, issueRefs ...map[int]r.IssueBrief) []richSegment {
	var refs map[int]r.IssueBrief
	if len(issueRefs) > 0 {
		refs = issueRefs[0]
	}
	return splitRichSegmentsFull(src, allowMarkdown, false, refs)
}

func splitRichSegmentsFull(src string, allowMarkdown, splitHeadings bool, refs map[int]r.IssueBrief) []richSegment {
	if !strings.Contains(src, "|") && !strings.Contains(src, "{{") && (!splitHeadings || !strings.Contains(src, ". ")) {
		return []richSegment{{kind: segText, text: src}}
	}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var segs []richSegment
	var buf []string
	flushText := func() {
		if len(buf) == 0 {
			return
		}
		joined := strings.Join(buf, "\n")
		if strings.TrimSpace(joined) != "" {
			segs = append(segs, richSegment{kind: segText, text: joined})
		}
		buf = nil
	}
	preDepth := 0
	fence := ""
	hasSpecial := false
	headingCount := 0
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		t := strings.TrimSpace(line)
		opens := len(htmlPreOpen.FindAllStringIndex(line, -1))
		closes := len(htmlPreClose.FindAllStringIndex(line, -1))
		if preDepth > 0 {
			buf = append(buf, line)
			preDepth += opens - closes
			if preDepth < 0 {
				preDepth = 0
			}
			continue
		}
		if allowMarkdown && fence != "" {
			buf = append(buf, line)
			if t == fence {
				fence = ""
			}
			continue
		}
		if allowMarkdown && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")) {
			fence = t[:3]
			buf = append(buf, line)
			continue
		}
		if opens > 0 {
			preDepth += opens - closes
			if preDepth < 0 {
				preDepth = 0
			}
			buf = append(buf, line)
			continue
		}
		if tm := textileTOCLine.FindStringSubmatch(t); tm != nil {
			flushText()
			segs = append(segs, richSegment{kind: segTOC, tocAlign: tm[1]})
			hasSpecial = true
			continue
		}
		if cm := collapseOpen.FindStringSubmatch(t); cm != nil {
			title := strings.TrimSpace(cm[1])
			if title == "" {
				title = "展开详情"
			}
			j := i + 1
			var bodyLines []string
			foundEnd := false
			for j < len(lines) {
				if strings.TrimSpace(lines[j]) == "}}" {
					foundEnd = true
					break
				}
				bodyLines = append(bodyLines, lines[j])
				j++
			}
			if foundEnd {
				flushText()
				segs = append(segs, richSegment{kind: segCollapse, collapseTitle: title, collapseBody: strings.Join(bodyLines, "\n")})
				hasSpecial = true
				i = j
				continue
			}
		}
		if isPipeTableRow(t) {
			j := i
			var block []string
			for j < len(lines) {
				jt := strings.TrimSpace(lines[j])
				if !isPipeTableRow(jt) {
					break
				}
				block = append(block, jt)
				j++
			}
			if rows := parseRichTableBlockWithRefs(block, allowMarkdown, refs); len(rows) > 0 {
				flushText()
				segs = append(segs, richSegment{kind: segTable, tableRows: rows})
				hasSpecial = true
				i = j - 1
				continue
			}
		}
		if splitHeadings {
			if lvl, _, anchor, ok := parseHeadingLine(line); ok {
				flushText()
				segs = append(segs, richSegment{
					kind:          segHeading,
					text:          line,
					headingIdx:    headingCount,
					headingLevel:  lvl,
					headingAnchor: anchor,
				})
				headingCount++
				hasSpecial = true
				continue
			}
		}
		buf = append(buf, line)
	}
	if !hasSpecial {
		return []richSegment{{kind: segText, text: src}}
	}
	flushText()
	return segs
}

func (m *model) renderTOCCard(state *tabViewState, headings []tocHeading, rightStyle bool) {
	if len(headings) == 0 {
		return
	}
	minLvl := 6
	for _, h := range headings {
		if h.level < minLvl {
			minLvl = h.level
		}
	}
	bg := theme.Faint
	border := theme.Border
	radius := float32(8)
	padX, padY, gap := float32(14), float32(10), float32(4)
	titleColor := theme.InkMuted
	linkColor := theme.Accent
	hoverBg := theme.Blue
	pressBg := theme.BlueHover
	indentStep := 16
	fontSize := float32(13)
	if rightStyle {
		bg = theme.TOCBg
		border = theme.TOCBorder
		radius = 4
		padX, padY, gap = 12, 10, 2
		titleColor = theme.Text
		linkColor = theme.TOCLink
		hoverBg = theme.TOCHover
		pressBg = theme.TOCPress
		indentStep = 12
		fontSize = 12.5
	}
	v.Column().FillWidth().Background(bg).Border(1, border).Radius(radius).PadX(padX).PadY(padY).Gap(gap).Children(func() {
		v.Text("目录").FontSize(13).Bold().Color(titleColor)
		for idx, h := range headings {
			hd := h
			v.Key(fmt.Sprintf("toc-%d-%s", idx, hd.anchor))
			indent := float32(max(hd.level-minLvl, 0) * indentStep)
			btn := components.Hoverable(
				v.ButtonBase("目录 "+hd.title).FillWidth().Radius(4).PadX(6).PadY(2).PadLeft(6+indent),
				hoverBg, pressBg,
			).Children(func() {
				v.Row().FillWidth().Items(v.Center).Children(func() {
					v.Text(hd.title).FontSize(fontSize).Color(linkColor).Ellipsis().Basis(0).Grow(1)
				})
			})
			if btn.Clicked() {
				clearNoteHighlight(state)
				state.jumpToHeadingIdx = hd.index
				state.highlightHeadingIdx = hd.index
				state.jumpToHeadingFrames = 6
				state.pinHeading = true
				state.pinHeadingHasApplied = false
			}
		}
	})
}
