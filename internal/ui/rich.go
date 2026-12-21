package ui

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	md "github.com/vivaui/viva/ui/markdown"
	r "reddesk/internal/redmine"
)

const enableMarkdownSyntax = false

var (
	heading        = regexp.MustCompile(`^h([1-6])\. +`)
	textileUL      = regexp.MustCompile(`^(\*+)\s+(.*)$`)
	textileOL      = regexp.MustCompile(`^(#+)\s+(.*)$`)
	textileBC      = regexp.MustCompile(`^bc(?:\.|\([^()]*\)\.)\s+(.*)$`)
	mdRuleLine     = regexp.MustCompile(`^(?:---+|\*\*\*+|___+)$`)
	mdOrderedLine  = regexp.MustCompile(`^[0-9]+[.)]\s+`)
	textileImage   = regexp.MustCompile(`(?i)!(?:(?:[<>=]|\{[^{}!]*\}|\([^()!]*\)|\[[^\[\]!]*\]|\s)+\.?\s*)?((?:[^!\n]+\.(?:png|jpe?g|gif|webp|mp4|mov|webm|mkv|avi|m4v)|[^!\s]*/attachments/(?:download/|thumbnail/)?[0-9]+)(?:\?[^!\s]*)?)(?:\([^!]*\))?\s*!(?::https?://[^\s]+)?`)
	attachmentPath = regexp.MustCompile(`(?:^|/)attachments/(?:download/|thumbnail/)?([0-9]+)(?:/[^/]*)?$`)
	textileCode    = regexp.MustCompile(`@([^@\n]+)@`)
	textileBold    = regexp.MustCompile(`(^|[[:space:]\(（\[【])\*([^*\n]+)\*([[:space:]\)）\]】，。；：、,.!?;:]|$)`)
	textileItalic  = regexp.MustCompile(`(^|[[:space:]\(（])_([^_\n]+)_([[:space:]\)），。；：、,.!?;:]|$)`)
	textileStrike  = regexp.MustCompile(`(^|[[:space:]])-([^\s-][^\n-]*[^\s-]|[^\s-])-([[:space:]，。；：、,.!?;:]|$)`)
	textileUnder   = regexp.MustCompile(`(^|[[:space:]])\+([^\s+][^\n+]*[^\s+]|[^\s+])\+([[:space:]，。；：、,.!?;:]|$)`)
	textileSpan    = regexp.MustCompile(`%\{([^{}\n]*)\}([^%\n]+)%`)
	textileLink    = regexp.MustCompile(`"([^"]+)":(https?://[^[:space:]]+)`)
	noteAnchor     = regexp.MustCompile(`^#note-[0-9]+`)
	issueLinkPath  = regexp.MustCompile(`/issues/([0-9]+)(?:$|[?#])`)

	textileCellMod = regexp.MustCompile(`^(?:(?:_|<|>|=|<>|\{[^{}]*\}|\([^()]*\)|/[0-9]+|\\[0-9]+)+\.)\s*`)
	mdTableSepCell = regexp.MustCompile(`^:?-{1,}:?$`)

	htmlPreOpen   = regexp.MustCompile(`(?is)^<pre(?:\s[^>]*)?>\s*(.*)$`)
	htmlCodeOpen  = regexp.MustCompile(`(?is)^<code(?:\s+([^>]*))?>\s*(.*)$`)
	htmlCodeClass = regexp.MustCompile(`(?i)\bclass\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	htmlPreClose  = regexp.MustCompile(`(?is)(?:</code>\s*)?</pre>\s*$`)
	htmlCodeClose = regexp.MustCompile(`(?is)</code>\s*$`)
)

type richContext struct {
	baseURL       string
	project       string
	localImages   map[string][]byte
	localVer      int
	allowMarkdown bool
	issueRefs     map[int]r.IssueBrief
	issueRefVer   int
}

func (c richContext) key() string {
	mdFlag := "0"
	if c.allowMarkdown {
		mdFlag = "1"
	}
	return c.baseURL + "|" + c.project + "|" + strconv.Itoa(c.localVer) + "|" + strconv.Itoa(c.issueRefVer) + "|" + mdFlag
}

func isPipeTableRow(trimmed string) bool {
	return len(trimmed) >= 3 && strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|") && strings.Count(trimmed, "|") >= 2
}

func splitTableCells(row string) []string {
	s := strings.TrimSpace(row)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	var cells []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == '|' {
			cells = append(cells, s[start:i])
			start = i + 1
		}
	}
	cells = append(cells, s[start:])
	return cells
}

func isMarkdownTableSeparator(row string) bool {
	if !isPipeTableRow(row) {
		return false
	}
	cells := splitTableCells(row)
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		c = strings.TrimSpace(c)
		if !mdTableSepCell.MatchString(c) {
			return false
		}
	}
	return true
}

func parseTextileCell(raw string) (text, align string, isHeader bool) {
	s := strings.TrimSpace(raw)
	if m := textileCellMod.FindString(s); m != "" {
		mod := m[:strings.IndexByte(m, '.')]
		isHeader = strings.Contains(mod, "_")
		switch {
		case strings.Contains(mod, "="):
			align = "center"
		case strings.Contains(mod, "<>"):
			align = "left"
		case strings.Contains(mod, ">"):
			align = "right"
		case strings.Contains(mod, "<"):
			align = "left"
		}
		s = strings.TrimSpace(s[len(m):])
	}
	return s, align, isHeader
}

func escapeTablePipe(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '|' && (i == 0 || s[i-1] != '\\') {
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func convertTextileTable(block []string, ctx richContext) []string {
	type parsedCell struct {
		text  string
		align string
	}
	rows := make([][]parsedCell, 0, len(block))
	cols := 0
	for _, rawLine := range block {
		rawCells := splitTableCells(rawLine)
		row := make([]parsedCell, 0, len(rawCells))
		if len(rawCells) > 0 {
			for _, rc := range rawCells {
				txt, align, _ := parseTextileCell(rc)
				if ctx.allowMarkdown {
					txt = escapeTablePipe(transformInline(txt, ctx))
				} else {
					txt = escapeTablePipe(transformTextileInline(txt, ctx))
				}
				row = append(row, parsedCell{text: txt, align: align})
			}
		}
		if len(row) > cols {
			cols = len(row)
		}
		rows = append(rows, row)
	}
	if cols == 0 || len(rows) == 0 {
		return block
	}
	aligns := make([]string, cols)
	for _, row := range rows {
		for c := 0; c < len(row); c++ {
			if aligns[c] == "" && row[c].align != "" {
				aligns[c] = row[c].align
			}
		}
	}
	formatRow := func(row []parsedCell) string {
		parts := make([]string, cols)
		for c := 0; c < cols; c++ {
			if c < len(row) {
				parts[c] = strings.TrimSpace(row[c].text)
			}
		}
		return "| " + strings.Join(parts, " | ") + " |"
	}
	sep := make([]string, cols)
	for c := 0; c < cols; c++ {
		switch aligns[c] {
		case "center":
			sep[c] = ":---:"
		case "right":
			sep[c] = "---:"
		default:
			sep[c] = "---"
		}
	}
	out := make([]string, 0, len(rows)+1)
	out = append(out, formatRow(rows[0]))
	out = append(out, "| "+strings.Join(sep, " | ")+" |")
	for _, row := range rows[1:] {
		out = append(out, formatRow(row))
	}
	return out
}

func formatMarkdownTableBlock(block []string, ctx richContext) []string {
	out := make([]string, 0, len(block))
	for i, line := range block {
		if i == 1 {
			out = append(out, line)
			continue
		}
		cells := splitTableCells(line)
		parts := make([]string, len(cells))
		for c, cell := range cells {
			parts[c] = strings.TrimSpace(escapeTablePipe(transformInline(strings.TrimSpace(cell), ctx)))
		}
		out = append(out, "| "+strings.Join(parts, " | ")+" |")
	}
	return out
}

func isSafeLinkBase(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}

func escapeMDLabel(s string) string {
	return strings.NewReplacer("[", "\\[", "]", "\\]").Replace(s)
}

func wikiLinkURL(target string, ctx richContext) (label, dest string, ok bool) {
	if !isSafeLinkBase(ctx.baseURL) {
		return "", "", false
	}
	inner := strings.TrimSpace(target)
	if inner == "" {
		return "", "", false
	}
	customLabel := ""
	if bar := strings.IndexByte(inner, '|'); bar >= 0 {
		customLabel = strings.TrimSpace(inner[bar+1:])
		inner = strings.TrimSpace(inner[:bar])
	}
	proj := ctx.project
	if colon := strings.IndexByte(inner, ':'); colon >= 0 {
		p := strings.TrimSpace(inner[:colon])
		if p != "" {
			proj = p
		}
		inner = strings.TrimSpace(inner[colon+1:])
	}
	anchor := ""
	if hash := strings.IndexByte(inner, '#'); hash >= 0 {
		anchor = strings.TrimSpace(inner[hash+1:])
		inner = strings.TrimSpace(inner[:hash])
	}
	page := inner
	if page == "" || proj == "" {
		return "", "", false
	}
	if customLabel != "" {
		label = customLabel
	} else {
		label = page
	}
	dest = strings.TrimRight(strings.TrimSpace(ctx.baseURL), "/") + "/projects/" + url.PathEscape(proj) + "/wiki/" + url.PathEscape(page)
	if anchor != "" {
		dest += "#" + url.PathEscape(anchor)
	}
	return escapeMDLabel(label), dest, true
}

func isIdentByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func isIssuePrefixBlocked(b byte) bool {
	return isIdentByte(b) || b == '/' || b == '&' || b == '#'
}

func formatIssueRefLink(hashes, id int, anchor, prevOut, base string, ctx richContext) string {
	dest := base + "/issues/" + strconv.Itoa(id) + anchor
	brief, ok := ctx.issueRefs[id]
	if hashes == 2 {
		if ok && strings.TrimSpace(brief.Subject) != "" {
			label := fmt.Sprintf("#%d: %s", id, strings.TrimSpace(brief.Subject))
			if strings.TrimSpace(brief.Tracker) != "" {
				label = fmt.Sprintf("%s #%d: %s", strings.TrimSpace(brief.Tracker), id, strings.TrimSpace(brief.Subject))
			}
			link := "[" + escapeMDLabel(label) + "](" + dest + ")"
			if brief.Closed || r.IsDimmedIssueStatus(brief.Status, false, "") {
				return "~~" + link + "~~"
			}
			return link
		}
		return "[##" + strconv.Itoa(id) + "](" + dest + ")"
	}
	if ok {
		label := fmt.Sprintf("#%d", id)
		tracker := strings.TrimSpace(brief.Tracker)
		if tracker != "" {
			trimmedPrev := strings.ToLower(prevOut)
			prefix := strings.ToLower(tracker) + " "
			if !strings.HasSuffix(trimmedPrev, prefix) {
				label = fmt.Sprintf("%s #%d", tracker, id)
			}
		}
		link := "[" + escapeMDLabel(label) + "](" + dest + ")"
		if brief.Closed || r.IsDimmedIssueStatus(brief.Status, false, "") {
			return "~~" + link + "~~"
		}
		return link
	}
	return "[#" + strconv.Itoa(id) + "](" + dest + ")"
}

func consumeIssueRef(s string, i int) (hashes, id int, anchor string, next int, ok bool) {
	n := len(s)
	if i >= n || s[i] != '#' || (i > 0 && isIssuePrefixBlocked(s[i-1])) {
		return 0, 0, "", 0, false
	}
	for i+hashes < n && s[i+hashes] == '#' {
		hashes++
	}
	if hashes == 0 || hashes >= 3 {
		return 0, 0, "", 0, false
	}
	j := i + hashes
	if j >= n || s[j] < '1' || s[j] > '9' {
		return 0, 0, "", 0, false
	}
	for j < n && s[j] >= '0' && s[j] <= '9' && j-(i+hashes) < 8 {
		j++
	}
	if j < n && (isIdentByte(s[j]) || (s[j] >= '0' && s[j] <= '9')) {
		return 0, 0, "", 0, false
	}
	parsed, err := strconv.Atoi(s[i+hashes : j])
	if err != nil || parsed <= 0 {
		return 0, 0, "", 0, false
	}
	next = j
	if j < n && s[j] == '#' {
		if m := noteAnchor.FindString(s[j:]); m != "" {
			anchor = m
			next = j + len(m)
		}
	}
	return hashes, parsed, anchor, next, true
}

func extractIssueRefIDs(src string, allowMarkdown bool) []int {
	if !strings.Contains(src, "#") {
		return nil
	}
	seen := make(map[int]bool)
	var out []int
	add := func(id int) {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	inPre := false
	fence := ""
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if inPre {
			if htmlPreClose.MatchString(t) {
				inPre = false
			}
			continue
		}
		if allowMarkdown && fence != "" {
			if t == fence {
				fence = ""
			}
			continue
		}
		if allowMarkdown && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")) {
			fence = t[:3]
			continue
		}
		if pm := htmlPreOpen.FindStringSubmatch(t); pm != nil {
			if !htmlPreClose.MatchString(pm[1]) {
				inPre = true
			}
			continue
		}
		if textileBC.MatchString(t) {
			continue
		}
		for i := 0; i < len(line); {
			if allowMarkdown && line[i] == '`' {
				ticks := 1
				for i+ticks < len(line) && line[i+ticks] == '`' {
					ticks++
				}
				if end := strings.Index(line[i+ticks:], line[i:i+ticks]); end >= 0 {
					i += ticks + end + ticks
					continue
				}
				i += ticks
				continue
			}
			if line[i] == '@' {
				if loc := textileCode.FindStringIndex(line[i:]); loc != nil && loc[0] == 0 {
					i += loc[1]
					continue
				}
			}
			if strings.HasPrefix(line[i:], "http://") || strings.HasPrefix(line[i:], "https://") {
				end := i
				for end < len(line) && line[end] > ' ' && line[end] != ')' && line[end] != ']' {
					end++
				}
				i = end
				continue
			}
			if hashes, id, _, next, ok := consumeIssueRef(line, i); ok && hashes > 0 {
				add(id)
				i = next
				continue
			}
			i++
		}
	}
	return out
}

func expandRefs(s string, ctx richContext) string {
	if !isSafeLinkBase(ctx.baseURL) || (!strings.Contains(s, "[[") && !strings.Contains(s, "#")) {
		return s
	}
	base := strings.TrimRight(strings.TrimSpace(ctx.baseURL), "/")
	var b strings.Builder
	b.Grow(len(s))
	n := len(s)
	i := 0
	for i < n {
		// 跳过行内代码 `...`
		if s[i] == '`' {
			ticks := 1
			for i+ticks < n && s[i+ticks] == '`' {
				ticks++
			}
			end := strings.Index(s[i+ticks:], s[i:i+ticks])
			if end >= 0 {
				next := i + ticks + end + ticks
				b.WriteString(s[i:next])
				i = next
				continue
			}
			b.WriteString(s[i : i+ticks])
			i += ticks
			continue
		}
		// 跳过 Markdown 图片 ![...](...) 与链接 [...](...)
		if (s[i] == '[' || (s[i] == '!' && i+1 < n && s[i+1] == '[')) && !strings.HasPrefix(s[i:], "[[") {
			start := i
			if s[i] == '!' {
				start = i + 1
			}
			if closeBr := findClosingBracket(s, start); closeBr >= 0 && closeBr+1 < n && s[closeBr+1] == '(' {
				if closePar := findClosingParen(s, closeBr+1); closePar >= 0 {
					b.WriteString(s[i : closePar+1])
					i = closePar + 1
					continue
				}
			}
		}
		// 跳过裸 URL http:// / https://
		if strings.HasPrefix(s[i:], "http://") || strings.HasPrefix(s[i:], "https://") {
			end := i
			for end < n && s[end] > ' ' && s[end] != ')' && s[end] != ']' {
				end++
			}
			b.WriteString(s[i:end])
			i = end
			continue
		}
		// Wiki 内链 [[...]]
		if s[i] == '[' && i+1 < n && s[i+1] == '[' {
			if closeIdx := strings.Index(s[i+2:], "]]"); closeIdx >= 0 {
				inner := s[i+2 : i+2+closeIdx]
				if !strings.ContainsAny(inner, "\r\n") {
					if label, dest, ok := wikiLinkURL(inner, ctx); ok {
						b.WriteByte('[')
						b.WriteString(label)
						b.WriteString("](")
						b.WriteString(dest)
						b.WriteByte(')')
						i = i + 2 + closeIdx + 2
						continue
					}
				}
				b.WriteString(s[i : i+2+closeIdx+2])
				i = i + 2 + closeIdx + 2
				continue
			}
		}
		// 工单号引用 #1234 或 ##1234（跳过 >=3 个连续 # 以免影响标题）
		if hashes, id, anchor, next, ok := consumeIssueRef(s, i); ok {
			b.WriteString(formatIssueRefLink(hashes, id, anchor, b.String(), base, ctx))
			i = next
			continue
		}
		if s[i] == '#' {
			hashes := 0
			for i+hashes < n && s[i+hashes] == '#' {
				hashes++
			}
			b.WriteString(s[i : i+hashes])
			i += hashes
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func findClosingBracket(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == '[' {
			depth++
		} else if s[i] == ']' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func findClosingParen(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == '(' {
			depth++
		} else if s[i] == ')' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func escapeMarkdownInlinePlain(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '`', '*', '_', '~', '[', ']':
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func transformTextilePlain(chunk string) string {
	if chunk == "" {
		return ""
	}
	// 先展开 Textile span %{color:...}text%，确保 *%{color:red}提示：%* 可正常命中粗体
	chunk = textileSpan.ReplaceAllString(chunk, "$2")
	// 占位符保护已转换的 Textile 强调语法，避免后续转义 Markdown 符号误伤
	var placeholders []string
	stash := func(mdFrag string) string {
		key := fmt.Sprintf("\x00TX%d\x00", len(placeholders))
		placeholders = append(placeholders, mdFrag)
		return key
	}
	chunk = textileBold.ReplaceAllStringFunc(chunk, func(m string) string {
		sm := textileBold.FindStringSubmatch(m)
		if sm == nil || strings.HasPrefix(sm[2], "*") || strings.HasSuffix(sm[2], "*") {
			return m
		}
		return sm[1] + stash("**"+escapeMarkdownInlinePlain(sm[2])+"**") + sm[3]
	})
	chunk = textileItalic.ReplaceAllStringFunc(chunk, func(m string) string {
		sm := textileItalic.FindStringSubmatch(m)
		if sm == nil || strings.HasPrefix(sm[2], "_") || strings.HasSuffix(sm[2], "_") {
			return m
		}
		return sm[1] + stash("*"+escapeMarkdownInlinePlain(sm[2])+"*") + sm[3]
	})
	chunk = textileStrike.ReplaceAllStringFunc(chunk, func(m string) string {
		sm := textileStrike.FindStringSubmatch(m)
		if sm == nil {
			return m
		}
		return sm[1] + stash("~~"+escapeMarkdownInlinePlain(sm[2])+"~~") + sm[3]
	})
	chunk = textileUnder.ReplaceAllStringFunc(chunk, func(m string) string {
		sm := textileUnder.FindStringSubmatch(m)
		if sm == nil {
			return m
		}
		return sm[1] + escapeMarkdownInlinePlain(sm[2]) + sm[3]
	})

	// 剩余普通文本转义 MD 行内符号，再还原占位符
	var out strings.Builder
	out.Grow(len(chunk))
	for i := 0; i < len(chunk); {
		if chunk[i] == '\x00' && strings.HasPrefix(chunk[i:], "\x00TX") {
			if end := strings.IndexByte(chunk[i+3:], '\x00'); end >= 0 {
				idxStr := chunk[i+3 : i+3+end]
				if idx, err := strconv.Atoi(idxStr); err == nil && idx >= 0 && idx < len(placeholders) {
					out.WriteString(placeholders[idx])
					i = i + 3 + end + 1
					continue
				}
			}
		}
		switch chunk[i] {
		case '`', '*', '_', '~', '[', ']':
			out.WriteByte('\\')
		}
		out.WriteByte(chunk[i])
		i++
	}
	return out.String()
}

func transformTextileInline(line string, ctx richContext) string {
	base := strings.TrimRight(strings.TrimSpace(ctx.baseURL), "/")
	safeBase := isSafeLinkBase(ctx.baseURL)
	var b strings.Builder
	b.Grow(len(line))
	var plain strings.Builder
	flushPlain := func() {
		if plain.Len() > 0 {
			b.WriteString(transformTextilePlain(plain.String()))
			plain.Reset()
		}
	}
	n := len(line)
	for i := 0; i < n; {
		// 1. Textile 行内代码 @...@
		if line[i] == '@' {
			if loc := textileCode.FindStringIndex(line[i:]); loc != nil && loc[0] == 0 {
				flushPlain()
				code := line[i+1 : i+loc[1]-1]
				b.WriteByte('`')
				b.WriteString(code)
				b.WriteByte('`')
				i += loc[1]
				continue
			}
		}
		// 2. Textile 图片 !...!
		if line[i] == '!' {
			if sm := textileImage.FindStringSubmatchIndex(line[i:]); sm != nil && sm[0] == 0 {
				flushPlain()
				name := line[i+sm[2] : i+sm[3]]
				dest := strings.ReplaceAll(name, " ", "%20")
				if !strings.Contains(name, "/") {
					dest = strings.NewReplacer("#", "%23", "(", "%28", ")", "%29").Replace(dest)
				}
				b.WriteString("![" + escapeMDLabel(name) + "](" + dest + ")")
				i += sm[1]
				continue
			}
		}
		// 3. Textile 链接 "text":url
		if line[i] == '"' {
			if sm := textileLink.FindStringSubmatchIndex(line[i:]); sm != nil && sm[0] == 0 {
				flushPlain()
				label := line[i+sm[2] : i+sm[3]]
				dest := line[i+sm[4] : i+sm[5]]
				b.WriteString("[" + escapeMDLabel(label) + "](" + dest + ")")
				i += sm[1]
				continue
			}
		}
		// 4. 裸 URL http:// / https://
		if strings.HasPrefix(line[i:], "http://") || strings.HasPrefix(line[i:], "https://") {
			flushPlain()
			end := i
			for end < n && line[end] > ' ' && line[end] != ')' && line[end] != ']' {
				end++
			}
			b.WriteString(line[i:end])
			i = end
			continue
		}
		// 5. Wiki 内链 [[...]]
		if safeBase && line[i] == '[' && i+1 < n && line[i+1] == '[' {
			if closeIdx := strings.Index(line[i+2:], "]]"); closeIdx >= 0 {
				inner := line[i+2 : i+2+closeIdx]
				if !strings.ContainsAny(inner, "\r\n") {
					if label, dest, ok := wikiLinkURL(inner, ctx); ok {
						flushPlain()
						b.WriteByte('[')
						b.WriteString(label)
						b.WriteString("](")
						b.WriteString(dest)
						b.WriteByte(')')
						i = i + 2 + closeIdx + 2
						continue
					}
				}
			}
		}
		// 6. 工单快链 #1234 / ##1234
		if safeBase {
			if hashes, id, anchor, next, ok := consumeIssueRef(line, i); ok {
				prevOut := b.String() + plain.String()
				flushPlain()
				b.WriteString(formatIssueRefLink(hashes, id, anchor, prevOut, base, ctx))
				i = next
				continue
			}
		}
		plain.WriteByte(line[i])
		i++
	}
	flushPlain()
	return b.String()
}

func escapeMarkdownBlockPrefix(line string) string {
	trimmedLeft := strings.TrimLeft(line, " \t")
	if trimmedLeft == "" {
		return line
	}
	pad := line[:len(line)-len(trimmedLeft)]
	switch {
	case strings.HasPrefix(trimmedLeft, "```"),
		strings.HasPrefix(trimmedLeft, "~~~"),
		strings.HasPrefix(trimmedLeft, "# "),
		strings.HasPrefix(trimmedLeft, "##"),
		strings.HasPrefix(trimmedLeft, ">"),
		strings.HasPrefix(trimmedLeft, "- "),
		strings.HasPrefix(trimmedLeft, "+ "),
		mdRuleLine.MatchString(strings.TrimSpace(trimmedLeft)),
		mdOrderedLine.MatchString(trimmedLeft):
		return pad + "\\" + trimmedLeft
	}
	return line
}

func transformInline(line string, ctx richContext) string {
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
	line = applyTextileStyles(line)
	return expandRefs(line, ctx)
}

func applyTextileStyles(s string) string {
	if !strings.ContainsAny(s, "*_+-}%") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	n := len(s)
	i := 0
	for i < n {
		// 跳过行内代码 `...`
		if s[i] == '`' {
			ticks := 1
			for i+ticks < n && s[i+ticks] == '`' {
				ticks++
			}
			end := strings.Index(s[i+ticks:], s[i:i+ticks])
			if end >= 0 {
				next := i + ticks + end + ticks
				b.WriteString(s[i:next])
				i = next
				continue
			}
			b.WriteString(s[i : i+ticks])
			i += ticks
			continue
		}
		// 跳过 Markdown 图片 ![...](...) 与链接 [...](...)
		if (s[i] == '[' || (s[i] == '!' && i+1 < n && s[i+1] == '[')) && !strings.HasPrefix(s[i:], "[[") {
			start := i
			if s[i] == '!' {
				start = i + 1
			}
			if closeBr := findClosingBracket(s, start); closeBr >= 0 && closeBr+1 < n && s[closeBr+1] == '(' {
				if closePar := findClosingParen(s, closeBr+1); closePar >= 0 {
					b.WriteString(s[i : closePar+1])
					i = closePar + 1
					continue
				}
			}
		}
		next := n
		for j := i; j < n; j++ {
			if s[j] == '`' || s[j] == '[' || (s[j] == '!' && j+1 < n && s[j+1] == '[') {
				next = j
				break
			}
		}
		chunk := s[i:next]
		chunk = textileSpan.ReplaceAllString(chunk, "$2")
		chunk = textileBold.ReplaceAllString(chunk, "$1**$2**$3")
		chunk = textileItalic.ReplaceAllString(chunk, "$1*$2*$3")
		chunk = textileStrike.ReplaceAllString(chunk, "$1~~$2~~$3")
		chunk = textileUnder.ReplaceAllString(chunk, "$1$2$3")
		b.WriteString(chunk)
		i = next
	}
	return b.String()
}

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
	return markupWithContext(src, richContext{allowMarkdown: enableMarkdownSyntax})
}

func markupWithContext(src string, ctx richContext) string {
	if !ctx.allowMarkdown {
		return markupTextileOnly(src, ctx)
	}
	return markupWithMarkdown(src, ctx)
}

func markupTextileOnly(src string, ctx richContext) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	inPre := false
	preLang := ""
	var preLines []string

	flushPre := func() {
		out = append(out, formatCodeBlock(preLang, preLines)...)
		inPre = false
		preLang = ""
		preLines = nil
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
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
		if bm := textileBC.FindStringSubmatch(t); bm != nil {
			out = append(out, formatCodeBlock("", []string{bm[1]})...)
			continue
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
			if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
				out = append(out, "")
			}
			out = append(out, convertTextileTable(block, ctx)...)
			if j < len(lines) && strings.TrimSpace(lines[j]) != "" {
				out = append(out, "")
			}
			i = j - 1
			continue
		}
		if h := heading.FindStringSubmatch(line); h != nil {
			out = append(out, strings.Repeat("#", int(h[1][0]-'0'))+" "+transformTextileInline(line[len(h[0]):], ctx))
			continue
		}
		if strings.HasPrefix(line, "bq. ") {
			out = append(out, "> "+transformTextileInline(line[4:], ctx))
			continue
		}
		if ul := textileUL.FindStringSubmatch(line); ul != nil {
			indent := strings.Repeat("  ", len(ul[1])-1)
			out = append(out, indent+"- "+transformTextileInline(ul[2], ctx))
			continue
		}
		if ol := textileOL.FindStringSubmatch(line); ol != nil {
			indent := strings.Repeat("  ", len(ol[1])-1)
			out = append(out, indent+"1. "+transformTextileInline(ol[2], ctx))
			continue
		}
		converted := transformTextileInline(line, ctx)
		out = append(out, escapeMarkdownBlockPrefix(converted))
	}
	if inPre {
		flushPre()
	}
	return strings.Join(out, "\n")
}

func markupWithMarkdown(src string, ctx richContext) string {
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

	for i := 0; i < len(lines); i++ {
		line := lines[i]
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
			if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
				out = append(out, "")
			}
			if len(block) >= 2 && isMarkdownTableSeparator(block[1]) {
				out = append(out, formatMarkdownTableBlock(block, ctx)...)
			} else {
				out = append(out, convertTextileTable(block, ctx)...)
			}
			if j < len(lines) && strings.TrimSpace(lines[j]) != "" {
				out = append(out, "")
			}
			i = j - 1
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
		out = append(out, transformInline(line, ctx))
	}
	if inPre {
		flushPre()
	}
	return strings.Join(out, "\n")
}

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
	for _, decl := range strings.Split(rawStyle, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		if strings.ToLower(strings.TrimSpace(k)) != "color" {
			continue
		}
		val := strings.ToLower(strings.TrimSpace(v))
		if val == "" {
			continue
		}
		if c, ok := cssNamedColors[val]; ok {
			return c, true
		}
		if strings.HasPrefix(val, "#") {
			hx := val[1:]
			if len(hx) == 3 {
				hx = string([]byte{hx[0], hx[0], hx[1], hx[1], hx[2], hx[2]})
			}
			if len(hx) == 6 {
				rv, e1 := strconv.ParseUint(hx[0:2], 16, 8)
				gv, e2 := strconv.ParseUint(hx[2:4], 16, 8)
				bv, e3 := strconv.ParseUint(hx[4:6], 16, 8)
				if e1 == nil && e2 == nil && e3 == nil {
					return gfx.RGB(uint8(rv), uint8(gv), uint8(bv)), true
				}
			}
			continue
		}
		if strings.HasPrefix(val, "rgb(") && strings.HasSuffix(val, ")") {
			parts := strings.Split(val[4:len(val)-1], ",")
			if len(parts) == 3 {
				rv, e1 := strconv.Atoi(strings.TrimSpace(parts[0]))
				gv, e2 := strconv.Atoi(strings.TrimSpace(parts[1]))
				bv, e3 := strconv.Atoi(strings.TrimSpace(parts[2]))
				if e1 == nil && e2 == nil && e3 == nil {
					return gfx.RGB(uint8(min(max(rv, 0), 255)), uint8(min(max(gv, 0), 255)), uint8(min(max(bv, 0), 255))), true
				}
			}
		}
	}
	return gfx.Color{}, false
}

func extractColorSpans(src string) []richColorSpan {
	if !strings.Contains(src, "%{") {
		return nil
	}
	var out []richColorSpan
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	inPre := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if inPre {
			if htmlPreClose.MatchString(t) {
				inPre = false
			}
			continue
		}
		if pm := htmlPreOpen.FindStringSubmatch(t); pm != nil {
			if !htmlPreClose.MatchString(pm[1]) {
				inPre = true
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
	inPre := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if inPre {
			if htmlPreClose.MatchString(t) {
				inPre = false
			}
			continue
		}
		if pm := htmlPreOpen.FindStringSubmatch(t); pm != nil {
			if !htmlPreClose.MatchString(pm[1]) {
				inPre = true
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

func paintRichOverlays(d *v.DrawContext, doc *richDocument) {
	if doc == nil {
		return
	}
	plain := doc.PlainText()
	if plain == "" {
		return
	}
	selS, selE := doc.Selection.Range([]byte(plain))

	// 1. 为已关闭/已验证/已拒绝的任务快链叠加柔和置灰遮罩（底层已有删除线）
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
			if spansOverlap(pos, end, selS, selE) {
				continue
			}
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
				if w > 0.5 && r0.Y+r0.Height >= d.Rect.Y && r0.Y <= d.Rect.Y+d.Rect.Height {
					d.Canvas.Fill(gfx.Rect{X: r0.X - 1, Y: r0.Y, Width: w + 2, Height: r0.Height}, gfx.RGBA(255, 255, 255, 0.56))
				}
				segStart = segEnd
			}
		}
	}

	// 2. 重绘 Textile %{color:...}text% 彩色文本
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
			if spansOverlap(pos, end, selS, selE) {
				continue
			}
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
				if w > 0.5 && r0.Y+r0.Height >= d.Rect.Y && r0.Y <= d.Rect.Y+d.Rect.Height {
					rect := gfx.Rect{X: r0.X, Y: r0.Y, Width: w + 1, Height: r0.Height}
					d.Canvas.Fill(gfx.Rect{X: rect.X - 0.5, Y: rect.Y, Width: rect.Width + 1, Height: rect.Height}, gfx.RGB(255, 255, 255))
					d.Canvas.Label(frag, rect, style)
				}
				segStart = segEnd
			}
		}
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

type richDocument struct {
	md.State
	ctxKey       string
	rawSrc       string
	images       map[int]bool
	attachments  []r.Attachment
	localBitMap  map[string]gfx.Bitmap
	localImgs    map[string][]byte
	localVer     int
	paintY       float32
	sel          v.TextSelection
	controlID    gfx.ID
	menuOpen     bool
	menuAt       gfx.Rect
	downOnLink   bool
	downLink     int
	moved        bool
	press        gfx.Point
	colorSpans   []richColorSpan
	dimmedSpans  []string
	issueRefs    map[int]r.IssueBrief
	hoveringLink bool
	hoverLinkID  int
	hoverAnchor  gfx.Rect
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
			m.navigateToRow(row, true)
			return
		}
	}
	m.openExternal(dest)
}

func (m *model) rich(state *tabViewState, id, src string, ctx richContext, attachments []r.Attachment) {
	if state.raw || src == "" {
		body(src)
		return
	}
	if ids := extractIssueRefIDs(src, ctx.allowMarkdown); len(ids) > 0 {
		delay := time.Duration(0)
		if strings.HasPrefix(id, "编辑器预览-") {
			delay = 350 * time.Millisecond
		}
		m.EnsureIssueRefs(ids, delay)
	}
	ck := ctx.key()
	doc := state.read.docs[id]
	if doc == nil {
		doc = &richDocument{
			State:       md.State{Source: markupWithContext(src, ctx), Style: md.Style{Size: 15, LineHeight: 23, FillTables: true}},
			ctxKey:      ck,
			rawSrc:      src,
			images:      make(map[int]bool),
			attachments: attachments,
			localBitMap: make(map[string]gfx.Bitmap),
			localImgs:   ctx.localImages,
			localVer:    ctx.localVer,
			colorSpans:  extractColorSpans(src),
			dimmedSpans: extractDimmedLinkLabels(src, ctx),
			issueRefs:   ctx.issueRefs,
		}
		doc.Style.Image = func(dest string) (gfx.Bitmap, bool) {
			if a, ok := inlineImage(dest, m.Base, doc.attachments); ok {
				doc.images[a.ID] = true
				p := m.previewFor(state, a)
				return p.bitmap, p.bitmap.Width > 0
			}
			if len(doc.localImgs) > 0 {
				name := strings.TrimPrefix(path.Base(strings.TrimPrefix(dest, "attachment:")), ".")
				if decoded, err := url.PathUnescape(name); err == nil {
					name = decoded
				}
				cacheKey := strings.ToLower(name)
				if bm, ok := doc.localBitMap[cacheKey]; ok {
					return bm, bm.Width > 0
				}
				for fname, raw := range doc.localImgs {
					if strings.EqualFold(fname, name) && len(raw) > 0 {
						bm, err := decodePicture(raw)
						if err == nil {
							m.localBitmapSeq++
							bm.ID = (1 << 60) | m.localBitmapSeq
							bm.Version = 1
							doc.localBitMap[cacheKey] = bm
							return bm, bm.Width > 0
						}
					}
				}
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
				prevHover, prevID := doc.hoveringLink, doc.hoverLinkID
				nextHover, nextID := false, 0
				if li, isLink := doc.LinkIndex(event.Target); isLink {
					if issueID, ok := parseIssueIDFromURL(doc.Link(li)); ok {
						nextHover, nextID = true, issueID
						doc.hoverAnchor = gfx.Rect{X: event.X, Y: event.Y - 6, Width: 1, Height: 16}
					}
				}
				doc.hoveringLink = nextHover
				doc.hoverLinkID = nextID
				hoverChanged := prevHover != nextHover || prevID != nextID
				if !doc.sel.Dragging() {
					return gfx.EventResult{Repaint: hoverChanged}
				}
				if math.Abs(float64(event.X-doc.press.X)) >= 3 || math.Abs(float64(event.Y-doc.press.Y)) >= 3 {
					doc.moved = true
				}
				res := doc.sel.PointerWithText(event, at, textOf)
				doc.Selection = doc.sel.In(0)
				return gfx.EventResult{Handled: res.Handled, Repaint: res.Changed || hoverChanged}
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
				wasHover := doc.hoveringLink
				doc.hoveringLink = false
				doc.hoverLinkID = 0
				if !doc.sel.Dragging() {
					return gfx.EventResult{Repaint: wasHover}
				}
				res := doc.sel.PointerWithText(event, at, textOf)
				doc.Selection = doc.sel.In(0)
				doc.downOnLink = false
				return gfx.EventResult{Handled: res.Handled, Repaint: res.Changed || wasHover}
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
	} else if doc.ctxKey != ck || doc.rawSrc != src || len(doc.attachments) != len(attachments) {
		doc.ctxKey = ck
		doc.rawSrc = src
		doc.attachments = attachments
		doc.colorSpans = extractColorSpans(src)
		doc.dimmedSpans = extractDimmedLinkLabels(src, ctx)
		doc.issueRefs = ctx.issueRefs
		if doc.localVer != ctx.localVer {
			doc.localVer = ctx.localVer
			doc.localImgs = ctx.localImages
			clear(doc.localBitMap)
		}
		doc.Source = markupWithContext(src, ctx)
		doc.Relayout()
	}
	h := max(float32(24), doc.Height())
	imageCount := len(doc.images)
	box := md.View("富文本 "+id, &doc.State).FillWidth().Height(h).Shrink(0)
	box = box.HitWith(box.N().ID, "富文本 "+id, gfx.HitOptions{
		Role:   gfx.RoleGroup,
		Cursor: gfx.PointerCursorText,
	}).DrawOver(func(d *v.DrawContext) {
		doc.controlID = d.Node.ID
		doc.paintY = d.Rect.Y
		paintRichOverlays(d, doc)
		if doc.hoveringLink && doc.hoverLinkID > 0 && d.Theme != nil && d.Frame != nil {
			tip := formatIssueTooltip(doc.hoverLinkID, doc.issueRefs)
			components.BeginTooltip(d.Canvas, *d.Theme, d.Frame.GetBounds(), doc.hoverAnchor, components.TooltipOptions{Layer: v.TooltipLayer}).Paint(tip)
		}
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
