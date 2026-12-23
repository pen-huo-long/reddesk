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

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	md "github.com/vivaui/viva/ui/markdown"
	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

const enableMarkdownSyntax = false

var (
	heading        = regexp.MustCompile(`^h([1-6])\. +`)
	textileUL      = regexp.MustCompile(`^(\*+)\s+(.*)$`)
	textileOL      = regexp.MustCompile(`^(#+)\s+(.*)$`)
	textileMixed   = regexp.MustCompile(`^([*#]+)\s+(.*)$`)
	textileBC      = regexp.MustCompile(`^bc(?:\.|\([^()]*\)\.)\s+(.*)$`)
	textileQuote   = regexp.MustCompile(`^(>+)\s*(.*)$`)
	textileFNDef   = regexp.MustCompile(`^fn([0-9]+)\.\s+(.*)$`)
	textileFNRef   = regexp.MustCompile(`\[([0-9]+)\]`)
	textileTOCLine = regexp.MustCompile(`^\{\{([<>]?)toc\}\}$`)
	collapseOpen   = regexp.MustCompile(`^\{\{collapse(?:\(([^)]*)\))?\s*$`)
	issueMacroRe   = regexp.MustCompile(`(?is)^#([1-9][0-9]{0,7})(#[nN][oO][tT][eE]-[0-9]+)?<code\s+class="([^"]*\bissue\b[^"]*)">(.*?)</code>`)
	notextileRe    = regexp.MustCompile(`(?is)<notextile>(.*?)</notextile>`)
	attachLinkQRe  = regexp.MustCompile(`^attachment:"([^"\r\n]+)"`)
	attachLinkRe   = regexp.MustCompile(`^attachment:([^\s\r\n<>"'()（）]+)`)
	mdRuleLine     = regexp.MustCompile(`^(?:---+|\*\*\*+|___+)$`)
	mdOrderedLine  = regexp.MustCompile(`^[0-9]+[.)]\s+`)
	textileImage   = regexp.MustCompile(`(?i)!(?:(?:[<>=]|\{[^{}!]*\}|\([^()!]*\)|\[[^\[\]!]*\]|\s)+\.?\s*)?((?:[^!\n]+\.(?:png|jpe?g|gif|webp|mp4|mov|webm|mkv|avi|m4v)|[^!\s]*/attachments/(?:download/|thumbnail/)?[0-9]+)(?:\?[^!\s]*)?)(?:\([^!]*\))?\s*!(?::(https?://[^\s<>"'）)]+))?`)
	attachmentPath = regexp.MustCompile(`(?:^|/)attachments/(?:download/|thumbnail/)?([0-9]+)(?:/[^/]*)?$`)
	textileCode    = regexp.MustCompile(`@([^@\n]+)@`)
	textileBoldIt  = regexp.MustCompile(`(^|[[:space:]\(（\[【])_\*([^*\n]+)\*_([[:space:]\)）\]】，。；：、,.!?;:]|$)`)
	textileItBold  = regexp.MustCompile(`(^|[[:space:]\(（\[【])\*_([^_\n]+)_\*([[:space:]\)）\]】，。；：、,.!?;:]|$)`)
	textileBold    = regexp.MustCompile(`(^|[[:space:]\(（\[【])\*([^*\n]+)\*([[:space:]\)）\]】，。；：、,.!?;:]|$)`)
	textileItalic  = regexp.MustCompile(`(^|[[:space:]\(（])_([^_\n]+)_([[:space:]\)），。；：、,.!?;:]|$)`)
	textileStrike  = regexp.MustCompile(`(^|[[:space:]])-([^\s-][^\n-]*[^\s-]|[^\s-])-([[:space:]，。；：、,.!?;:]|$)`)
	textileUnder   = regexp.MustCompile(`(^|[[:space:]])\+([^\s+][^\n+]*[^\s+]|[^\s+])\+([[:space:]，。；：、,.!?;:]|$)`)
	textileSpan    = regexp.MustCompile(`%\{([^{}\n]*)\}([^%\n]+)%`)
	textileLink    = regexp.MustCompile(`"([^"]+)":(https?://)`)
	mentionToken   = regexp.MustCompile(`^@([A-Za-z][A-Za-z0-9_.-]{1,31})`)
	noteAnchor     = regexp.MustCompile(`^#note-[0-9]+`)
	issueLinkPath  = regexp.MustCompile(`/issues/([0-9]+)(?:$|[?#])`)

	textileCellMod = regexp.MustCompile(`^(?:(?:_|<|>|=|<>|\{[^{}]*\}|\([^()]*\)|/[0-9]+|\\[0-9]+)+\.)\s*`)
	mdTableSepCell = regexp.MustCompile(`^:?-{1,}:?$`)

	htmlPreOpen   = regexp.MustCompile(`(?is)<pre(?:\s[^>]*)?>`)
	htmlPreClose  = regexp.MustCompile(`(?is)</pre>`)
	htmlCodeOpen  = regexp.MustCompile(`(?is)^<code(?:\s+([^>]*))?>\s*(.*)$`)
	htmlCodeClass = regexp.MustCompile(`(?i)\bclass\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	htmlCodeClose = regexp.MustCompile(`(?is)</code>\s*$`)
)

type richContext struct {
	baseURL       string
	project       string
	attachments   []r.Attachment
	localImages   map[string][]byte
	localVer      int
	allowMarkdown bool
	issueRefs     map[int]r.IssueBrief
	issueRefVer   int
	userLogins    map[string]string
	userVer       int
	branchMRs     map[string]gitlab.MergeRequest
	branchMRVer   int
	dark          bool
	onDoc         func(*richDocument)
}

func (c richContext) key() string {
	mdFlag := "0"
	if c.allowMarkdown {
		mdFlag = "1"
	}
	darkFlag := "0"
	if c.dark {
		darkFlag = "1"
	}
	return c.baseURL + "|" + c.project + "|" + strconv.Itoa(c.localVer) + "|" + strconv.Itoa(c.issueRefVer) + "|" + strconv.Itoa(c.userVer) + "|" + strconv.Itoa(c.branchMRVer) + "|" + mdFlag + "|" + darkFlag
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

type cellAttrs struct {
	text     string
	align    string
	isHeader bool
	color    gfx.Color
	hasColor bool
	bg       gfx.Color
	hasBg    bool
	colspan  int
	rowspan  int
}

func parseCellStyleValue(rawStyle, key string) (gfx.Color, bool) {
	target := strings.ToLower(strings.TrimSpace(key))
	for _, decl := range strings.Split(rawStyle, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok || strings.ToLower(strings.TrimSpace(k)) != target {
			continue
		}
		return parseColorToken(v)
	}
	return gfx.Color{}, false
}

func parseColorToken(raw string) (gfx.Color, bool) {
	val := strings.ToLower(strings.TrimSpace(raw))
	if val == "" {
		return gfx.Color{}, false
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
		return gfx.Color{}, false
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
	return gfx.Color{}, false
}

func parseTextileCellFull(raw string) cellAttrs {
	s := strings.TrimSpace(raw)
	out := cellAttrs{colspan: 1, rowspan: 1}
	if m := textileCellMod.FindString(s); m != "" {
		mod := m[:strings.IndexByte(m, '.')]
		out.isHeader = strings.Contains(mod, "_")
		switch {
		case strings.Contains(mod, "="):
			out.align = "center"
		case strings.Contains(mod, "<>"):
			out.align = "left"
		case strings.Contains(mod, ">"):
			out.align = "right"
		case strings.Contains(mod, "<"):
			out.align = "left"
		}
		// 提取 {color:...; background:...}
		for i := 0; i < len(mod); {
			if mod[i] == '{' {
				if end := strings.IndexByte(mod[i+1:], '}'); end >= 0 {
					styleStr := mod[i+1 : i+1+end]
					if c, ok := parseCellStyleValue(styleStr, "color"); ok {
						out.color, out.hasColor = c, true
					}
					if bg, ok := parseCellStyleValue(styleStr, "background"); ok {
						out.bg, out.hasBg = bg, true
					} else if bg, ok := parseCellStyleValue(styleStr, "background-color"); ok {
						out.bg, out.hasBg = bg, true
					}
					i += end + 2
					continue
				}
			}
			// 跨列 \N
			if mod[i] == '\\' {
				j := i + 1
				for j < len(mod) && mod[j] >= '0' && mod[j] <= '9' {
					j++
				}
				if j > i+1 {
					if n, err := strconv.Atoi(mod[i+1 : j]); err == nil && n > 1 {
						out.colspan = min(n, 20)
					}
					i = j
					continue
				}
			}
			// 跨行 /N
			if mod[i] == '/' {
				j := i + 1
				for j < len(mod) && mod[j] >= '0' && mod[j] <= '9' {
					j++
				}
				if j > i+1 {
					if n, err := strconv.Atoi(mod[i+1 : j]); err == nil && n > 1 {
						out.rowspan = min(n, 20)
					}
					i = j
					continue
				}
			}
			i++
		}
		s = strings.TrimSpace(s[len(m):])
	}
	out.text = s
	return out
}

func parseTextileCell(raw string) (text, align string, isHeader bool) {
	c := parseTextileCellFull(raw)
	return c.text, c.align, c.isHeader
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
	inner := strings.TrimSpace(target)
	if inner == "" {
		return "", "", false
	}
	customLabel := ""
	if bar := strings.IndexByte(inner, '|'); bar >= 0 {
		customLabel = strings.TrimSpace(inner[bar+1:])
		inner = strings.TrimSpace(inner[:bar])
	}
	// 文档内锚点链接 [[#锚点]] / [[#锚点|显示文字]]
	if strings.HasPrefix(inner, "#") {
		anchor := strings.TrimSpace(strings.TrimPrefix(inner, "#"))
		if anchor == "" {
			return "", "", false
		}
		label = anchor
		if customLabel != "" {
			label = customLabel
		}
		return escapeMDLabel(label), "reddesk-anchor:#" + url.QueryEscape(anchor), true
	}
	if !isSafeLinkBase(ctx.baseURL) {
		return "", "", false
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
			label := fmt.Sprintf("#%d%s: %s", id, anchor, strings.TrimSpace(brief.Subject))
			if strings.TrimSpace(brief.Tracker) != "" {
				label = fmt.Sprintf("%s #%d%s: %s", strings.TrimSpace(brief.Tracker), id, anchor, strings.TrimSpace(brief.Subject))
			}
			link := "[" + escapeMDLabel(label) + "](" + dest + ")"
			if brief.Closed || r.IsDimmedIssueStatus(brief.Status, false, "") {
				return "~~" + link + "~~"
			}
			return link
		}
		return "[##" + strconv.Itoa(id) + anchor + "](" + dest + ")"
	}
	if ok {
		label := fmt.Sprintf("#%d%s", id, anchor)
		tracker := strings.TrimSpace(brief.Tracker)
		if tracker != "" {
			trimmedPrev := strings.ToLower(prevOut)
			prefix := strings.ToLower(tracker) + " "
			if !strings.HasSuffix(trimmedPrev, prefix) {
				label = fmt.Sprintf("%s #%d%s", tracker, id, anchor)
			}
		}
		link := "[" + escapeMDLabel(label) + "](" + dest + ")"
		if brief.Closed || r.IsDimmedIssueStatus(brief.Status, false, "") {
			return "~~" + link + "~~"
		}
		return link
	}
	return "[#" + strconv.Itoa(id) + anchor + "](" + dest + ")"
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

func consumeIssueMacro(line string, i int) (id int, anchor, cls, customText string, next int, ok bool) {
	if i >= len(line) || line[i] != '#' {
		return 0, "", "", "", 0, false
	}
	if i > 0 && isIssuePrefixBlocked(line[i-1]) {
		return 0, "", "", "", 0, false
	}
	sm := issueMacroRe.FindStringSubmatchIndex(line[i:])
	if sm == nil || sm[0] != 0 {
		return 0, "", "", "", 0, false
	}
	parsed, err := strconv.Atoi(line[i+sm[2] : i+sm[3]])
	if err != nil || parsed <= 0 {
		return 0, "", "", "", 0, false
	}
	if sm[4] >= 0 && sm[5] >= 0 {
		anchor = line[i+sm[4] : i+sm[5]]
	}
	cls = line[i+sm[6] : i+sm[7]]
	customText = strings.TrimSpace(line[i+sm[8] : i+sm[9]])
	return parsed, anchor, cls, customText, i + sm[1], true
}

func formatIssueMacroLink(id int, anchor, cls, customText, base string, ctx richContext) string {
	dest := base + "/issues/" + strconv.Itoa(id) + anchor
	brief, ok := ctx.issueRefs[id]
	clsLower := " " + strings.ToLower(cls) + " "
	wantTracker := strings.Contains(clsLower, " tracker ")
	wantID := strings.Contains(clsLower, " id ")

	var label string
	switch {
	case customText != "":
		label = customText
	case ok:
		var prefixParts []string
		if wantTracker && strings.TrimSpace(brief.Tracker) != "" {
			prefixParts = append(prefixParts, strings.TrimSpace(brief.Tracker))
		}
		if wantID {
			prefixParts = append(prefixParts, fmt.Sprintf("#%d%s", id, anchor))
		}
		subj := strings.TrimSpace(brief.Subject)
		if len(prefixParts) > 0 && subj != "" {
			label = strings.Join(prefixParts, " ") + ": " + subj
		} else if len(prefixParts) > 0 {
			label = strings.Join(prefixParts, " ")
		} else if subj != "" {
			label = subj
		} else {
			label = fmt.Sprintf("#%d%s", id, anchor)
		}
	default:
		label = fmt.Sprintf("#%d%s", id, anchor)
	}
	link := "[" + escapeMDLabel(label) + "](" + dest + ")"
	if ok && (brief.Closed || r.IsDimmedIssueStatus(brief.Status, false, "")) {
		return "~~" + link + "~~"
	}
	return link
}

func formatAttachmentLink(filename, base string, ctx richContext) (string, bool) {
	name := strings.TrimSpace(filename)
	if name == "" {
		return "", false
	}
	dest := ""
	for i := len(ctx.attachments) - 1; i >= 0; i-- {
		a := ctx.attachments[i]
		if a.ID > 0 && strings.EqualFold(a.Filename, name) {
			if isSafeLinkBase(base) {
				dest = base + "/attachments/download/" + strconv.Itoa(a.ID) + "/" + url.PathEscape(a.Filename)
			}
			break
		}
	}
	if dest == "" && isSafeLinkBase(base) {
		dest = base + "/attachments/" + url.PathEscape(name)
	}
	if dest == "" {
		return name, true
	}
	return "[" + escapeMDLabel(name) + "](" + dest + ")", true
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
	preDepth := 0
	fence := ""
	for _, line := range lines {
		t := strings.TrimSpace(line)
		opens := len(htmlPreOpen.FindAllStringIndex(line, -1))
		closes := len(htmlPreClose.FindAllStringIndex(line, -1))
		if preDepth > 0 || opens > 0 {
			preDepth += opens - closes
			if preDepth < 0 {
				preDepth = 0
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
				if _, next, ok := consumeTextileCode(line, i); ok {
					i = next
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
			if id, _, _, _, next, ok := consumeIssueMacro(line, i); ok {
				add(id)
				i = next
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

func matchBranchMR(s string, i int, branchMRs map[string]gitlab.MergeRequest) (branch string, mr gitlab.MergeRequest, next int, ok bool) {
	if len(branchMRs) == 0 {
		return "", gitlab.MergeRequest{}, 0, false
	}
	if i > 0 {
		prev := s[i-1]
		if isASCIIAlphaNumUnder(prev) || prev == '/' || prev == '.' || prev == '-' {
			return "", gitlab.MergeRequest{}, 0, false
		}
		if prev == ':' && i >= 2 && (isASCIIAlphaNumUnder(s[i-2]) || s[i-2] == '-' || s[i-2] == '.') {
			return "", gitlab.MergeRequest{}, 0, false
		}
	}
	bestLen := 0
	for br, candidate := range branchMRs {
		if len(br) <= bestLen || !strings.HasPrefix(s[i:], br) || candidate.WebURL == "" {
			continue
		}
		end := i + len(br)
		if end < len(s) {
			nxt := s[end]
			if isASCIIAlphaNumUnder(nxt) || nxt == '/' || nxt == '.' || nxt == '-' {
				continue
			}
		}
		bestLen = len(br)
		branch = br
		mr = candidate
	}
	if bestLen == 0 {
		return "", gitlab.MergeRequest{}, 0, false
	}
	return branch, mr, i + bestLen, true
}

func expandRefs(s string, ctx richContext) string {
	hasBranch := len(ctx.branchMRs) > 0
	if (!isSafeLinkBase(ctx.baseURL) || (!strings.Contains(s, "[[") && !strings.Contains(s, "#"))) && !hasBranch {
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
		// 关联 GitLab 分支内联状态链接
		if hasBranch {
			if br, mr, next, ok := matchBranchMR(s, i, ctx.branchMRs); ok {
				label := gitlab.MRStateText(mr.State) + " · " + br
				ts := mr.MergedAt
				if ts == "" {
					ts = mr.UpdatedAt
				}
				if ts != "" {
					label += " (" + gitlab.FormatDateTime(ts) + ")"
				}
				b.WriteByte('[')
				b.WriteString(escapeMDLabel(label))
				b.WriteString("](")
				b.WriteString(mr.WebURL)
				b.WriteByte(')')
				i = next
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
	// 占位符保护已转换的 Textile 强调语法及 <notextile> 字面量，避免后续转义误伤
	var placeholders []string
	stash := func(mdFrag string) string {
		key := fmt.Sprintf("\x00TX%d\x00", len(placeholders))
		placeholders = append(placeholders, mdFrag)
		return key
	}
	// 先把 <notextile> 替换为临时占位符，再对其他强调语法替换，最后统一还原占位符
	// 注意：若粗体/斜体内部包含占位符，还原时先还原外层再递归还原内层
	chunk = notextileRe.ReplaceAllStringFunc(chunk, func(m string) string {
		sm := notextileRe.FindStringSubmatch(m)
		if sm == nil {
			return m
		}
		return stash(escapeMarkdownInlinePlain(sm[1]))
	})
	chunk = textileBoldIt.ReplaceAllStringFunc(chunk, func(m string) string {
		sm := textileBoldIt.FindStringSubmatch(m)
		if sm == nil {
			return m
		}
		return sm[1] + stash("***"+escapeMarkdownInlinePlain(sm[2])+"***") + sm[3]
	})
	chunk = textileItBold.ReplaceAllStringFunc(chunk, func(m string) string {
		sm := textileItBold.FindStringSubmatch(m)
		if sm == nil {
			return m
		}
		return sm[1] + stash("***"+escapeMarkdownInlinePlain(sm[2])+"***") + sm[3]
	})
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

	// 剩余普通文本转义 MD 行内符号，再循环还原占位符（支持粗体内嵌 <notextile>）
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
	res := out.String()
	for pass := 0; pass < 3 && strings.Contains(res, "\x00TX"); pass++ {
		var next strings.Builder
		next.Grow(len(res))
		for i := 0; i < len(res); {
			if res[i] == '\x00' && strings.HasPrefix(res[i:], "\x00TX") {
				if end := strings.IndexByte(res[i+3:], '\x00'); end >= 0 {
					idxStr := res[i+3 : i+3+end]
					if idx, err := strconv.Atoi(idxStr); err == nil && idx >= 0 && idx < len(placeholders) {
						next.WriteString(placeholders[idx])
						i = i + 3 + end + 1
						continue
					}
				}
			}
			next.WriteByte(res[i])
			i++
		}
		res = next.String()
	}
	return res
}

func trimTrailingURLPunct(raw string) (clean, trail string) {
	if raw == "" {
		return "", ""
	}
	end := len(raw)
	for end > 0 {
		// 先检查末尾常见的全角中文标点（UTF-8 3 字节）
		stripped := false
		for _, p := range []string{"）", "】", "》", "」", "』", "、", "。", "，", "；", "：", "！", "？", "”", "’"} {
			if strings.HasSuffix(raw[:end], p) {
				end -= len(p)
				stripped = true
				break
			}
		}
		if stripped {
			continue
		}
		b := raw[end-1]
		switch b {
		case '.', ',', ';', ':', '!', '?', '\'', '"':
			end--
			continue
		case ')':
			sub := raw[:end]
			if strings.Count(sub, ")") > strings.Count(sub, "(") {
				end--
				continue
			}
		case ']':
			sub := raw[:end]
			if strings.Count(sub, "]") > strings.Count(sub, "[") {
				end--
				continue
			}
		case '}':
			sub := raw[:end]
			if strings.Count(sub, "}") > strings.Count(sub, "{") {
				end--
				continue
			}
		}
		break
	}
	return raw[:end], raw[end:]
}

// scanURL 从 start（http:// 或 https://）扫描 ASCII URL，遇空白、引号、尖括号、反引号或任意非 ASCII 字符即停，
// 再剥离末尾句末标点与未配对右括号。返回的 end 为 cleanURL 结束后的原始字节下标。
func scanURL(s string, start int) (cleanURL string, end int) {
	if start >= len(s) {
		return "", start
	}
	i := start
	for i < len(s) {
		b := s[i]
		// 遇非 ASCII（如全角括号 （）、中文标点、汉字）或空白/危险定界符即终止
		if b <= ' ' || b >= 0x7f || b == '<' || b == '>' || b == '"' || b == '`' {
			break
		}
		i++
	}
	clean, _ := trimTrailingURLPunct(s[start:i])
	return clean, start + len(clean)
}

func isASCIIAlphaNumUnder(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

// consumeTextileCode 解析 Textile 行内代码 @code@：
// 左侧不能紧接标识符/点（避免邮箱）；扫描闭合 @ 时，若遇到新开 @ 后紧跟标识符字符：
// - 若其左侧是词内 ASCII 非分隔字符（如 "@admin1234@example@"、"@ssh root@10.0.0.1@"），视作代码内嵌 '@' 继续向后寻找闭合 '@'；
// - 否则（如 "@alice 和 @bob"）判定为下一个 @mention/代码起始，立即退出防止吞掉正文。
func consumeTextileCode(line string, i int) (code string, next int, ok bool) {
	n := len(line)
	if i >= n || line[i] != '@' {
		return "", 0, false
	}
	if i > 0 && (isASCIIAlphaNumUnder(line[i-1]) || line[i-1] == '.') {
		return "", 0, false
	}
	for j := i + 1; j < n; j++ {
		if line[j] == '\n' || line[j] == '\r' {
			return "", 0, false
		}
		if line[j] == '@' {
			if j == i+1 {
				return "", 0, false
			}
			// 若该 '@' 后紧跟标识符字符，区分词内嵌 '@' 与新的 @mention 起始
			if j+1 < n && isASCIIAlphaNumUnder(line[j+1]) {
				prev := line[j-1]
				if prev > ' ' && prev < 127 && prev != '(' && prev != '[' && prev != '{' && prev != '"' && prev != '\'' && prev != ',' && prev != ';' {
					continue
				}
				return "", 0, false
			}
			return line[i+1 : j], j + 1, true
		}
	}
	return "", 0, false
}

func formatMarkdownCodeSpan(code string) string {
	maxRun, cur := 0, 0
	for i := 0; i < len(code); i++ {
		if code[i] == '`' {
			cur++
			if cur > maxRun {
				maxRun = cur
			}
		} else {
			cur = 0
		}
	}
	if maxRun == 0 {
		return "`" + code + "`"
	}
	fence := strings.Repeat("`", maxRun+1)
	if strings.HasPrefix(code, "`") || strings.HasSuffix(code, "`") ||
		(strings.HasPrefix(code, " ") && strings.HasSuffix(code, " ") && strings.Trim(code, " ") != "") {
		return fence + " " + code + " " + fence
	}
	return fence + code + fence
}

func isMentionTrailingBlocked(b byte) bool {
	if b == '@' || b == '(' || b == '/' || b == '\\' || b == '[' || b == '{' || b == '=' || b == '+' || b == '<' || b == '>' {
		return true
	}
	return isASCIIAlphaNumUnder(b)
}

func consumeMention(line string, i int) (login string, next int, ok bool) {
	if i >= len(line) || line[i] != '@' {
		return "", 0, false
	}
	if i > 0 && (isASCIIAlphaNumUnder(line[i-1]) || line[i-1] == '.') {
		return "", 0, false
	}
	m := mentionToken.FindStringIndex(line[i:])
	if m == nil || m[0] != 0 {
		return "", 0, false
	}
	end := i + m[1]
	// 剥离尾部孤立的 . 或 -
	for end > i+2 && (line[end-1] == '.' || line[end-1] == '-') {
		end--
	}
	// 右侧紧接 '@'、'('、'/' 等代码/路径字符时不按 @mention 处理
	if end < len(line) && isMentionTrailingBlocked(line[end]) {
		return "", 0, false
	}
	return line[i+1 : end], end, true
}

func formatMentionDisplay(login string, userLogins map[string]string) string {
	if len(userLogins) > 0 {
		if name := strings.TrimSpace(userLogins[strings.ToLower(login)]); name != "" {
			return "@" + name
		}
	}
	return "@" + login
}

func extractMentionSpans(src string, userLogins map[string]string) []string {
	if !strings.Contains(src, "@") {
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
		for i := 0; i < len(line); {
			if line[i] == '@' {
				// 先识别行内代码 @code@，再识别单 @mention
				if _, next, ok := consumeTextileCode(line, i); ok {
					i = next
					continue
				}
				if login, next, ok := consumeMention(line, i); ok {
					out = append(out, formatMentionDisplay(login, userLogins))
					i = next
					continue
				}
			}
			if strings.HasPrefix(line[i:], "http://") || strings.HasPrefix(line[i:], "https://") {
				_, end := scanURL(line, i)
				if end > i {
					i = end
					continue
				}
			}
			i++
		}
	}
	return out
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
		// 0. <notextile>...</notextile> 字面量直出（防止内部 @ / * / _ 触发解析）
		if line[i] == '<' && strings.HasPrefix(strings.ToLower(line[i:]), "<notextile>") {
			if sm := notextileRe.FindStringSubmatchIndex(line[i:]); sm != nil && sm[0] == 0 {
				plain.WriteString(line[i : i+sm[1]])
				i += sm[1]
				continue
			}
		}
		// 1. 先解析 Textile 行内代码 @code@，失败再按 @mention 解析并转为真实姓名
		if line[i] == '@' {
			if code, next, ok := consumeTextileCode(line, i); ok {
				flushPlain()
				b.WriteString(formatMarkdownCodeSpan(code))
				i = next
				continue
			}
			if login, next, ok := consumeMention(line, i); ok {
				flushPlain()
				b.WriteString(escapeMarkdownInlinePlain(formatMentionDisplay(login, ctx.userLogins)))
				i = next
				continue
			}
		}
		// 2. Textile 图片 !...! 及图片链接 !img.png!:https://...
		if line[i] == '!' {
			if sm := textileImage.FindStringSubmatchIndex(line[i:]); sm != nil && sm[0] == 0 {
				flushPlain()
				name := line[i+sm[2] : i+sm[3]]
				dest := strings.ReplaceAll(name, " ", "%20")
				if !strings.Contains(name, "/") {
					dest = strings.NewReplacer("#", "%23", "(", "%28", ")", "%29").Replace(dest)
				}
				imgMD := "![" + escapeMDLabel(name) + "](" + dest + ")"
				if sm[4] >= 0 && sm[5] >= 0 {
					linkDest, _ := scanURL(line, i+sm[4])
					if linkDest != "" {
						imgMD = "[" + imgMD + "](" + linkDest + ")"
					}
				}
				b.WriteString(imgMD)
				i += sm[1]
				continue
			}
		}
		// 3. Textile 链接 "text":http(s)://...（按 ASCII 扫描并剥离末尾括号/中文标点）
		if line[i] == '"' {
			if sm := textileLink.FindStringSubmatchIndex(line[i:]); sm != nil && sm[0] == 0 {
				flushPlain()
				label := line[i+sm[2] : i+sm[3]]
				urlStart := i + sm[4]
				cleanDest, end := scanURL(line, urlStart)
				if cleanDest != "" {
					b.WriteString("[" + escapeMDLabel(label) + "](" + cleanDest + ")")
					i = end
					continue
				}
			}
		}
		// 4. 附件文件链接 attachment:"file name.zip" / attachment:file.zip
		if line[i] == 'a' && strings.HasPrefix(line[i:], "attachment:") {
			if qm := attachLinkQRe.FindStringSubmatchIndex(line[i:]); qm != nil && qm[0] == 0 {
				if link, ok := formatAttachmentLink(line[i+qm[2]:i+qm[3]], base, ctx); ok {
					flushPlain()
					b.WriteString(link)
					i += qm[1]
					continue
				}
			} else if am := attachLinkRe.FindStringSubmatchIndex(line[i:]); am != nil && am[0] == 0 {
				if link, ok := formatAttachmentLink(line[i+am[2]:i+am[3]], base, ctx); ok {
					flushPlain()
					b.WriteString(link)
					i += am[1]
					continue
				}
			}
		}
		// 5. 裸 URL http:// / https://（按 ASCII 扫描，保留末尾全角括号/中文标点在链接外）
		if strings.HasPrefix(line[i:], "http://") || strings.HasPrefix(line[i:], "https://") {
			cleanURL, end := scanURL(line, i)
			if cleanURL != "" && end > i {
				flushPlain()
				b.WriteString(cleanURL)
				i = end
				continue
			}
		}
		// 6. Wiki 内链 [[...]] 与文档内锚点 [[#锚点]]
		if line[i] == '[' && i+1 < n && line[i+1] == '[' {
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
		// 7. 问题宏插件 #1234<code class="issue tracker id">...</code>
		if safeBase && line[i] == '#' {
			if id, anchor, cls, customText, next, ok := consumeIssueMacro(line, i); ok {
				flushPlain()
				b.WriteString(formatIssueMacroLink(id, anchor, cls, customText, base, ctx))
				i = next
				continue
			}
		}
		// 8. 工单快链 #1234 / ##1234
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
	line = textileLink.ReplaceAllStringFunc(line, func(m string) string {
		sm := textileLink.FindStringSubmatchIndex(m)
		if sm == nil {
			return m
		}
		cleanDest, end := scanURL(m, sm[4])
		return "[" + escapeMDLabel(m[sm[2]:sm[3]]) + "](" + cleanDest + ")" + m[end:]
	})
	var cb strings.Builder
	cb.Grow(len(line))
	for i := 0; i < len(line); {
		if line[i] == '`' {
			ticks := 1
			for i+ticks < len(line) && line[i+ticks] == '`' {
				ticks++
			}
			if end := strings.Index(line[i+ticks:], line[i:i+ticks]); end >= 0 {
				next := i + ticks + end + ticks
				cb.WriteString(line[i:next])
				i = next
				continue
			}
			cb.WriteString(line[i : i+ticks])
			i += ticks
			continue
		}
		if line[i] == '@' {
			if code, next, ok := consumeTextileCode(line, i); ok {
				cb.WriteString(formatMarkdownCodeSpan(code))
				i = next
				continue
			}
		}
		cb.WriteByte(line[i])
		i++
	}
	line = cb.String()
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
	preDepth := 0
	preLang := ""
	var preLines []string
	var olCounts []int

	flushPre := func() {
		out = append(out, formatCodeBlock(preLang, preLines)...)
		preDepth = 0
		preLang = ""
		preLines = nil
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		t := strings.TrimSpace(line)
		if preDepth > 0 {
			olCounts = nil
			opens := len(htmlPreOpen.FindAllStringIndex(line, -1))
			closes := len(htmlPreClose.FindAllStringIndex(line, -1))
			nextDepth := preDepth + opens - closes
			if nextDepth <= 0 {
				rest := line
				if idx := lastPreCloseIndex(rest); idx >= 0 {
					rest = rest[:idx]
				}
				rest = strings.TrimRight(htmlCodeClose.ReplaceAllString(rest, ""), " \t")
				if strings.TrimSpace(rest) != "" {
					preLines = append(preLines, rest)
				}
				flushPre()
				continue
			}
			preDepth = nextDepth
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
			if htmlCodeClose.MatchString(t) && opens == 0 && closes == 0 {
				rest := strings.TrimRight(htmlCodeClose.ReplaceAllString(line, ""), " \t")
				if strings.TrimSpace(rest) != "" {
					preLines = append(preLines, rest)
				}
				continue
			}
			preLines = append(preLines, line)
			continue
		}
		if om := htmlPreOpen.FindStringIndex(line); om != nil {
			olCounts = nil
			opens := len(htmlPreOpen.FindAllStringIndex(line, -1))
			closes := len(htmlPreClose.FindAllStringIndex(line, -1))
			rest := line[om[1]:]
			// 剥离同行嵌套的外层 <pre>（如 <pre><pre><code class="json">）
			for {
				trimmed := strings.TrimSpace(rest)
				if innerOpen := htmlPreOpen.FindStringIndex(trimmed); innerOpen != nil && innerOpen[0] == 0 {
					rest = trimmed[innerOpen[1]:]
					continue
				}
				break
			}
			preDepth = opens - closes
			preLang = ""
			preLines = nil
			trimmedRest := strings.TrimSpace(rest)
			if cm := htmlCodeOpen.FindStringSubmatch(trimmedRest); cm != nil {
				preLang = extractCodeLang(cm[1])
				rest = cm[2]
			}
			if preDepth <= 0 {
				if idx := lastPreCloseIndex(rest); idx >= 0 {
					rest = rest[:idx]
				}
				rest = strings.TrimRight(htmlCodeClose.ReplaceAllString(rest, ""), " \t")
				if strings.TrimSpace(rest) != "" {
					preLines = append(preLines, rest)
				}
				flushPre()
			} else if strings.TrimSpace(rest) != "" {
				preLines = append(preLines, strings.TrimSpace(rest))
			}
			continue
		}
		if bm := textileBC.FindStringSubmatch(t); bm != nil {
			olCounts = nil
			out = append(out, formatCodeBlock("", []string{bm[1]})...)
			continue
		}
		if isPipeTableRow(t) {
			olCounts = nil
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
			olCounts = nil
			out = append(out, strings.Repeat("#", int(h[1][0]-'0'))+" "+transformTextileInline(line[len(h[0]):], ctx))
			continue
		}
		if strings.HasPrefix(line, "bq. ") {
			olCounts = nil
			out = append(out, "> "+transformTextileInline(line[4:], ctx))
			continue
		}
		if qm := textileQuote.FindStringSubmatch(line); qm != nil {
			olCounts = nil
			depth := len(qm[1])
			prefix := strings.Repeat("> ", depth)
			out = append(out, prefix+transformTextileInline(qm[2], ctx))
			continue
		}
		if fm := textileFNDef.FindStringSubmatch(line); fm != nil {
			olCounts = nil
			out = append(out, fmt.Sprintf("**[%s]** %s", fm[1], transformTextileInline(fm[2], ctx)))
			continue
		}
		if mm := textileMixed.FindStringSubmatch(line); mm != nil {
			marker := mm[1]
			depth := len(marker)
			if len(olCounts) > depth {
				olCounts = olCounts[:depth]
			} else {
				for len(olCounts) < depth {
					olCounts = append(olCounts, 0)
				}
			}
			indent := strings.Repeat("  ", depth-1)
			bullet := "- "
			if marker[depth-1] == '#' {
				olCounts[depth-1]++
				bullet = fmt.Sprintf("%d. ", olCounts[depth-1])
			} else {
				olCounts[depth-1] = 0
			}
			out = append(out, indent+bullet+transformTextileInline(mm[2], ctx))
			continue
		}
		olCounts = nil
		converted := transformTextileInline(line, ctx)
		out = append(out, escapeMarkdownBlockPrefix(converted))
	}
	if preDepth > 0 {
		flushPre()
	}
	return strings.Join(out, "\n")
}

func lastPreCloseIndex(s string) int {
	all := htmlPreClose.FindAllStringIndex(s, -1)
	if len(all) == 0 {
		return -1
	}
	return all[len(all)-1][0]
}

func markupWithMarkdown(src string, ctx richContext) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	fence := ""
	inPre := false
	preLang := ""
	var preLines []string
	var olCounts []int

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
		if pm := htmlPreOpen.FindStringIndex(line); pm != nil {
			opens := len(htmlPreOpen.FindAllStringIndex(line, -1))
			closes := len(htmlPreClose.FindAllStringIndex(line, -1))
			if opens > closes {
				inPre = true
			}
			out = append(out, line)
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
		if strings.HasPrefix(line, "# ") && (len(olCounts) > 0 || (i+1 < len(lines) && strings.HasPrefix(lines[i+1], "# "))) {
			if len(olCounts) == 0 {
				olCounts = []int{0}
			}
			olCounts[0]++
			line = fmt.Sprintf("%d. %s", olCounts[0], line[2:])
		} else {
			olCounts = nil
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
	// 用独立且与控件 ID 无冲突的范围为非链接图片覆写默认箭头光标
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
		hitID := gfx.Item(int(0x60000000 | ((baseID*64 + uint64(idx)) & 0x0fffffff)))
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

type richDocument struct {
	md.State
	ctxKey         string
	rawSrc         string
	images         map[int]bool
	attachments    []r.Attachment
	localBitMap    map[string]gfx.Bitmap
	localDecoding  map[string]bool
	localImgs      map[string][]byte
	localVer       int
	paintY         float32
	sel            v.TextSelection
	controlID      gfx.ID
	menuOpen       bool
	menuAt         gfx.Rect
	downOnLink     bool
	downLink       int
	moved          bool
	press          gfx.Point
	colorSpans     []richColorSpan
	underlineSpans []string
	dimmedSpans    []string
	mentionSpans   []string
	headings       []tocHeading
	issueRefs      map[int]r.IssueBrief
	userLogins     map[string]string
	hoveringLink   bool
	hoverLinkID    int
	hoverTarget    gfx.ID
	hoverAnchor    gfx.Rect
	imgHitSeed     uint64
	overlayKey     overlayLayoutKey
	overlayValid   bool
	overlayItems   []cachedOverlayItem
}

func (d *richDocument) clearSelection() {
	d.sel.Clear()
	d.Selection = v.TextRange{}
}

func (d *richDocument) selectAll() {
	d.sel.SelectAll(1, func(int) int { return d.TextLen() })
	d.Selection = d.sel.In(0)
}

type headingBoxRef struct {
	idx    int
	anchor string
	box    v.Box
}

type parsedRichCache struct {
	src           string
	allowMarkdown bool
	splitHeadings bool
	issueRefVer   int
	refsCount     int
	refIDs        []int
	segs          []richSegment
	headings      []tocHeading
}

type reading struct {
	ctx      context.Context
	docs     map[string]*richDocument
	parsed   map[string]*parsedRichCache
	previews map[int]*preview
	slots    chan struct{}
	videoID  int
}

func (m *model) clearOtherSelections(state *tabViewState, keep *richDocument) {
	state.selection = v.TextSelectionState{}
	state.headerSelection = v.TextSelectionState{}
	state.breadcrumbSelection = v.TextSelectionState{}
	for _, d := range state.read.docs {
		if d != keep {
			d.clearSelection()
		}
	}
}

func (m *model) activateLinkWithState(state *tabViewState, dest string) {
	if dest == "" {
		return
	}
	if strings.HasPrefix(dest, "reddesk-anchor:#") {
		rawAnchor := strings.TrimPrefix(dest, "reddesk-anchor:#")
		if decoded, err := url.QueryUnescape(rawAnchor); err == nil {
			rawAnchor = decoded
		}
		if state != nil && strings.TrimSpace(rawAnchor) != "" {
			clearNoteHighlight(state)
			if idx, ok := lookupHeadingAnchorIndex(state.headingAnchorIndex, rawAnchor); ok {
				state.jumpToHeadingIdx = idx
				state.highlightHeadingIdx = idx
				state.jumpToHeadingFrames = 6
				state.pinHeading = true
				state.pinHeadingHasApplied = false
			}
		}
		return
	}
	if state != nil {
		clearNoteHighlight(state)
	}
	if c := m.MediaClient(); c != nil {
		if row, ok := c.ParseLink(dest); ok {
			m.navigateToRow(row, true)
			return
		}
	}
	m.openExternal(dest)
}

func (m *model) activateLink(dest string) {
	m.activateLinkWithState(nil, dest)
}

type tableCell struct {
	text     string
	align    string
	isHeader bool
	color    gfx.Color
	hasColor bool
	bg       gfx.Color
	hasBg    bool
	colspan  int
	rowspan  int
	covered  bool
	covTop   bool // true 表示该占位格被上方 rowspan 覆盖（不应画上边框）
}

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

func parseRichTableBlock(block []string, allowMarkdown bool) [][]tableCell {
	return parseRichTableBlockWithRefs(block, allowMarkdown, nil)
}

func parseRichTableBlockWithRefs(block []string, allowMarkdown bool, issueRefs map[int]r.IssueBrief) [][]tableCell {
	if len(block) == 0 {
		return nil
	}
	isGFM := allowMarkdown && len(block) >= 2 && isMarkdownTableSeparator(block[1])
	var colAligns []string
	if isGFM {
		sepCells := splitTableCells(block[1])
		colAligns = make([]string, len(sepCells))
		for c, sc := range sepCells {
			t := strings.TrimSpace(sc)
			switch {
			case strings.HasPrefix(t, ":") && strings.HasSuffix(t, ":"):
				colAligns[c] = "center"
			case strings.HasSuffix(t, ":"):
				colAligns[c] = "right"
			default:
				colAligns[c] = "left"
			}
		}
	}
	rawRows := make([][]tableCell, 0, len(block))
	for rIdx, rawLine := range block {
		if isGFM && rIdx == 1 {
			continue
		}
		rawCells := splitTableCells(rawLine)
		row := make([]tableCell, 0, len(rawCells))
		for cIdx, rc := range rawCells {
			if isGFM {
				align := ""
				if cIdx < len(colAligns) {
					align = colAligns[cIdx]
				}
				row = append(row, tableCell{text: strings.TrimSpace(rc), align: align, isHeader: rIdx == 0, colspan: 1, rowspan: 1})
			} else {
				ca := parseTextileCellFull(rc)
				if rIdx == 0 && !ca.hasBg {
					ca.isHeader = true
				}
				row = append(row, tableCell{
					text:     ca.text,
					align:    ca.align,
					isHeader: ca.isHeader,
					color:    ca.color,
					hasColor: ca.hasColor,
					bg:       ca.bg,
					hasBg:    ca.hasBg,
					colspan:  ca.colspan,
					rowspan:  ca.rowspan,
				})
			}
		}
		rawRows = append(rawRows, row)
	}
	if len(rawRows) == 0 {
		return nil
	}

	// 处理问题宏 next-td-state：若当前格含 next-td-state 且下一格为空，填入工单状态
	if len(issueRefs) > 0 {
		for ri := range rawRows {
			for ci := 0; ci+1 < len(rawRows[ri]); ci++ {
				if strings.Contains(strings.ToLower(rawRows[ri][ci].text), "next-td-state") && strings.TrimSpace(rawRows[ri][ci+1].text) == "" {
					if sm := issueMacroRe.FindStringSubmatch(rawRows[ri][ci].text); sm != nil {
						if id, err := strconv.Atoi(sm[1]); err == nil && id > 0 {
							if brief, ok := issueRefs[id]; ok && strings.TrimSpace(brief.Status) != "" {
								rawRows[ri][ci+1].text = brief.Status
							}
						}
					}
				}
			}
		}
	}

	// 展开 colspan / rowspan 到二维网格，确定真实列数
	numRows := len(rawRows)
	grid := make([][]tableCell, numRows)
	maxCols := 0
	for ri := 0; ri < numRows; ri++ {
		col := 0
		for _, cell := range rawRows[ri] {
			for col < len(grid[ri]) && grid[ri][col].covered {
				col++
			}
			cs := max(cell.colspan, 1)
			rs := max(cell.rowspan, 1)
			if ri+rs > numRows {
				rs = numRows - ri
			}
			needCols := col + cs
			if needCols > maxCols {
				maxCols = needCols
			}
			for r := ri; r < ri+rs; r++ {
				for len(grid[r]) < needCols {
					grid[r] = append(grid[r], tableCell{colspan: 1, rowspan: 1})
				}
			}
			placed := cell
			placed.colspan = cs
			placed.rowspan = rs
			grid[ri][col] = placed
			for r := ri; r < ri+rs; r++ {
				for c := col; c < col+cs; c++ {
					if r == ri && c == col {
						continue
					}
					grid[r][c] = tableCell{covered: true, covTop: r > ri, colspan: 1, rowspan: 1}
				}
			}
			col += cs
		}
	}
	if maxCols == 0 {
		return nil
	}
	for ri := range grid {
		for len(grid[ri]) < maxCols {
			grid[ri] = append(grid[ri], tableCell{colspan: 1, rowspan: 1})
		}
	}
	return grid
}

// splitRichSegments 将正文安全切分为普通文本段、pipe 表格段、TOC 目录段与折叠块段（跳过嵌套 <pre> 和代码围栏）。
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

func plainCellText(raw string) string {
	s := strings.TrimSpace(raw)
	s = textileSpan.ReplaceAllString(s, "$2")
	s = textileLink.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("*", "", "_", "", "+", "", "-", "").Replace(s)
	return strings.TrimSpace(s)
}

func computeTableColWidths(rows [][]tableCell, maxTableW float32) ([]float32, float32) {
	if len(rows) == 0 || len(rows[0]) == 0 {
		return nil, 0
	}
	cols := len(rows[0])
	colWidths := make([]float32, cols)
	for c := 0; c < cols; c++ {
		var maxW float32 = 48
		for ri := 0; ri < len(rows); ri++ {
			cell := rows[ri][c]
			if cell.covered || cell.colspan > 1 {
				continue
			}
			txt := plainCellText(cell.text)
			if txt == "" {
				continue
			}
			var lineMax float32
			for _, ln := range strings.Split(txt, "\n") {
				w := estimateTextWidth(strings.TrimSpace(ln), 14)
				if cell.isHeader || ri == 0 {
					w *= 1.08
				}
				if w > lineMax {
					lineMax = w
				}
			}
			need := lineMax + 24
			if need > maxW {
				maxW = need
			}
		}
		colWidths[c] = min(max(maxW, 48), 360)
	}
	// 处理跨列 colspan 单元格的最小宽度需求
	for ri := 0; ri < len(rows); ri++ {
		for ci := 0; ci < cols; ci++ {
			cell := rows[ri][ci]
			if cell.covered || cell.colspan <= 1 {
				continue
			}
			span := min(cell.colspan, cols-ci)
			var curSum float32
			for k := ci; k < ci+span; k++ {
				curSum += colWidths[k]
			}
			need := estimateTextWidth(plainCellText(cell.text), 14) + 24
			if need > curSum {
				extra := (need - curSum) / float32(span)
				for k := ci; k < ci+span; k++ {
					colWidths[k] += extra
				}
			}
		}
	}
	borderTotal := float32(cols-1) + 2
	var sumW float32
	for _, w := range colWidths {
		sumW += w
	}
	totalW := sumW + borderTotal
	if maxTableW > 0 && totalW > maxTableW {
		avail := max(maxTableW-borderTotal, float32(cols)*36)
		scale := avail / sumW
		sumW = 0
		for i := range colWidths {
			colWidths[i] = max(colWidths[i]*scale, 36)
			sumW += colWidths[i]
		}
		totalW = sumW + borderTotal
	}
	return colWidths, totalW
}

func isPlainTableCell(txt string) bool {
	if txt == "" {
		return true
	}
	if strings.ContainsAny(txt, "*_+~^@%!\":#[<\\`\n") {
		return false
	}
	if strings.Contains(txt, "://") || strings.Contains(txt, " -") || strings.HasPrefix(txt, "-") {
		return false
	}
	return true
}

func (m *model) renderBorderedTable(state *tabViewState, idPrefix string, seg *richSegment, ctx richContext, attachments []r.Attachment) {
	rows := seg.tableRows
	if len(rows) == 0 {
		return
	}
	cols := len(rows[0])
	if cols == 0 {
		return
	}
	availW := state.contentWidth - 16
	if availW <= 80 {
		if strings.HasPrefix(idPrefix, "编辑器预览-") {
			availW = 500
		} else {
			availW = 760
		}
	}
	if seg.tableColWidths == nil || seg.tableColAvailW != availW {
		seg.tableColWidths, seg.tableTotalW = computeTableColWidths(rows, availW)
		seg.tableColAvailW = availW
	}
	colWidths, totalW := seg.tableColWidths, seg.tableTotalW
	spanWidth := func(ci, span int) float32 {
		var w float32
		for k := ci; k < ci+span && k < len(colWidths); k++ {
			w += colWidths[k]
		}
		if span > 1 {
			w += float32(span - 1)
		}
		return w
	}
	v.Column().Width(totalW).Shrink(0).Border(1, theme.Border).Radius(6).Children(func() {
		for ri, row := range rows {
			if ri > 0 {
				// 分割线逐列绘制，使跨行 rowspan 单元格视觉上贯通
				v.Row().FillWidth().Height(1).Children(func() {
					for ci := 0; ci < cols; {
						cell := row[ci]
						span := max(cell.colspan, 1)
						if ci+span > cols {
							span = cols - ci
						}
						if ci > 0 {
							v.Column().Width(1).Shrink(0).Background(theme.Border)
						}
						bg := theme.Border
						if cell.covered && cell.covTop {
							bg = theme.White
						}
						v.Column().Width(spanWidth(ci, span)).Shrink(0).Background(bg)
						ci += span
					}
				})
			}
			rowBox := v.Row().FillWidth().Items(v.Stretch)
			rowBox.Children(func() {
				for ci := 0; ci < cols; ci++ {
					cell := row[ci]
					if cell.covered && !cell.covTop {
						continue
					}
					if ci > 0 {
						v.Column().Width(1).Shrink(0).Background(theme.Border)
					}
					span := max(cell.colspan, 1)
					if ci+span > cols {
						span = cols - ci
					}
					cBox := v.Column().Width(spanWidth(ci, span)).Shrink(0).PadX(10).PadY(6).Justify(v.Center)
					if cell.hasBg {
						cBox = cBox.Background(cell.bg)
					} else if cell.isHeader || ri == 0 {
						cBox = cBox.Background(theme.Faint)
					}
					if cell.covered && cell.covTop {
						cBox.Children(func() { v.Text(" ").FontSize(14) })
						continue
					}
					cBox.Children(func() {
						txt := strings.TrimSpace(cell.text)
						if txt == "" {
							v.Text(" ").FontSize(14)
							return
						}
						alignBox := v.Row().FillWidth()
						switch cell.align {
						case "center":
							alignBox = alignBox.Justify(v.Center)
						case "right":
							alignBox = alignBox.Justify(v.End)
						}
						alignBox.Children(func() {
							if isPlainTableCell(txt) {
								t := v.Wrap(txt).FontSize(14)
								if cell.align == "center" || cell.align == "right" {
									t = t.MaxWidth(max(spanWidth(ci, span)-20, 24))
								} else {
									t = t.FillWidth()
								}
								if cell.isHeader || ri == 0 {
									t = t.Bold()
								}
								if cell.hasColor {
									t = t.Color(cell.color)
								}
								return
							}
							cellSrc := txt
							if cell.hasColor && !strings.Contains(cellSrc, "%{") {
								cellSrc = fmt.Sprintf("%%{color:#%02x%02x%02x}%s%%", cell.color.Red, cell.color.Green, cell.color.Blue, cellSrc)
							}
							if cell.isHeader && !strings.HasPrefix(txt, "*") && !strings.Contains(txt, "\n") && !cell.hasColor {
								cellSrc = "*" + cellSrc + "*"
							}
							cellID := fmt.Sprintf("%s-r%dc%d", idPrefix, ri, ci)
							cellCtx := ctx
							cellCtx.attachments = attachments
							m.richBlock(state, cellID, cellSrc, cellCtx, attachments, 14, 21)
						})
					})
				}
			})
		}
	})
}

func (m *model) rich(state *tabViewState, id, src string, ctx richContext, attachments []r.Attachment) {
	m.richWithHeadings(state, id, src, ctx, attachments, nil)
}

type branchLineToken struct {
	text   string
	branch string
	mr     gitlab.MergeRequest
}

// splitLineBranchTokens splits a single non-code line around matched GitLab branch names,
// skipping inline code (`...`, @...@), Markdown links/images, and bare URLs.
func splitLineBranchTokens(line string, branchMRs map[string]gitlab.MergeRequest) ([]branchLineToken, bool) {
	if len(branchMRs) == 0 || line == "" {
		return nil, false
	}
	var tokens []branchLineToken
	matched := false
	segStart := 0
	n := len(line)
	for i := 0; i < n; {
		// 跳过反引号行内代码 `...`
		if line[i] == '`' {
			ticks := 1
			for i+ticks < n && line[i+ticks] == '`' {
				ticks++
			}
			if end := strings.Index(line[i+ticks:], line[i:i+ticks]); end >= 0 {
				i = i + ticks + end + ticks
				continue
			}
			i += ticks
			continue
		}
		// 跳过 Textile 行内代码 @...@
		if line[i] == '@' {
			if _, next, ok := consumeTextileCode(line, i); ok {
				i = next
				continue
			}
		}
		// 跳过 Markdown 图片/链接 [...](...) 或 ![...](...)
		if (line[i] == '[' || (line[i] == '!' && i+1 < n && line[i+1] == '[')) && !strings.HasPrefix(line[i:], "[[") {
			start := i
			if line[i] == '!' {
				start = i + 1
			}
			if closeBr := findClosingBracket(line, start); closeBr >= 0 && closeBr+1 < n && line[closeBr+1] == '(' {
				if closePar := findClosingParen(line, closeBr+1); closePar >= 0 {
					i = closePar + 1
					continue
				}
			}
		}
		// 跳过裸 URL http:// / https://
		if strings.HasPrefix(line[i:], "http://") || strings.HasPrefix(line[i:], "https://") {
			end := i
			for end < n && line[end] > ' ' && line[end] != ')' && line[end] != ']' {
				end++
			}
			i = end
			continue
		}
		if br, mr, next, ok := matchBranchMR(line, i, branchMRs); ok {
			if i > segStart {
				tokens = append(tokens, branchLineToken{text: line[segStart:i]})
			}
			tokens = append(tokens, branchLineToken{branch: br, mr: mr})
			matched = true
			i = next
			segStart = next
			continue
		}
		i++
	}
	if !matched {
		return nil, false
	}
	if segStart < n {
		tokens = append(tokens, branchLineToken{text: line[segStart:]})
	}
	return tokens, true
}

func (m *model) renderTextWithBranchMRs(state *tabViewState, segID, src string, ctx richContext, attachments []r.Attachment, fontSize, lineHeight float32) {
	if len(ctx.branchMRs) == 0 || src == "" {
		m.richBlock(state, segID, src, ctx, attachments, fontSize, lineHeight)
		return
	}
	type chunk struct {
		isBranch bool
		text     string
		tokens   []branchLineToken
	}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var chunks []chunk
	var buf []string
	flush := func() {
		if len(buf) == 0 {
			return
		}
		chunks = append(chunks, chunk{text: strings.Join(buf, "\n")})
		buf = nil
	}
	preDepth := 0
	fence := ""
	inBC := false
	hasBranch := false
	for _, line := range lines {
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
		if fence != "" {
			buf = append(buf, line)
			if t == fence {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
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
		if inBC {
			buf = append(buf, line)
			if t == "" {
				inBC = false
			}
			continue
		}
		if textileBC.MatchString(t) {
			inBC = true
			buf = append(buf, line)
			continue
		}
		if toks, ok := splitLineBranchTokens(line, ctx.branchMRs); ok {
			flush()
			chunks = append(chunks, chunk{isBranch: true, tokens: toks})
			hasBranch = true
			continue
		}
		buf = append(buf, line)
	}
	if !hasBranch {
		m.richBlock(state, segID, src, ctx, attachments, fontSize, lineHeight)
		return
	}
	flush()
	v.Column().FillWidth().Gap(2).Children(func() {
		for idx, ch := range chunks {
			if !ch.isBranch {
				if strings.TrimSpace(ch.text) == "" {
					continue
				}
				m.richBlock(state, fmt.Sprintf("%s-p%d", segID, idx), ch.text, ctx, attachments, fontSize, lineHeight)
				continue
			}
			v.Flow().FillWidth().Items(v.Center).Gap(5).Children(func() {
				for ti, tok := range ch.tokens {
					if tok.branch == "" {
						txt := strings.TrimSpace(tok.text)
						if txt != "" {
							v.Text(txt).FontSize(fontSize).Color(theme.Text)
						}
						continue
					}
					v.Key(fmt.Sprintf("%s-br-%d-%d", segID, idx, ti))
					m.renderBranchMRInline(tok.branch, tok.mr, branchMRWidgetLabels{
						linkLabel: fmt.Sprintf("打开正文分支 MR %s (%s-%d-%d)", tok.branch, segID, idx, ti),
						copyLabel: fmt.Sprintf("复制正文分支 %s (%s-%d-%d)", tok.branch, segID, idx, ti),
						pipeLabel: fmt.Sprintf("打开正文分支流水线 %d (%s-%d-%d)", tok.mr.ID, segID, idx, ti),
						tsKey:     fmt.Sprintf("body-br-ts-%s-%d-%d", segID, idx, ti),
					})
				}
			})
		}
	})
}

func (m *model) richWithHeadings(state *tabViewState, id, src string, ctx richContext, attachments []r.Attachment, onHeading func(headingBoxRef)) {
	if state.raw || src == "" {
		body(src)
		return
	}
	ctx.attachments = attachments
	splitHeadings := id == "Wiki" || strings.Contains(strings.ToLower(src), "toc}}")
	if state.read.parsed == nil {
		state.read.parsed = make(map[string]*parsedRichCache)
	}
	cached := state.read.parsed[id]
	if cached == nil || cached.src != src || cached.allowMarkdown != ctx.allowMarkdown || cached.splitHeadings != splitHeadings || cached.issueRefVer != ctx.issueRefVer || cached.refsCount != len(ctx.issueRefs) {
		refIDs := extractIssueRefIDs(src, ctx.allowMarkdown)
		if len(refIDs) > 0 {
			delay := time.Duration(0)
			if strings.HasPrefix(id, "编辑器预览-") {
				delay = 350 * time.Millisecond
			}
			m.EnsureIssueRefs(refIDs, delay)
		}
		segs := splitRichSegmentsFull(src, ctx.allowMarkdown, splitHeadings, ctx.issueRefs)
		var headings []tocHeading
		if !(len(segs) == 1 && segs[0].kind == segText) {
			headings = extractHeadings(src)
		}
		cached = &parsedRichCache{
			src:           src,
			allowMarkdown: ctx.allowMarkdown,
			splitHeadings: splitHeadings,
			issueRefVer:   ctx.issueRefVer,
			refsCount:     len(ctx.issueRefs),
			refIDs:        refIDs,
			segs:          segs,
			headings:      headings,
		}
		state.read.parsed[id] = cached
	}
	segs := cached.segs
	if len(segs) == 1 && segs[0].kind == segText {
		m.renderTextWithBranchMRs(state, id, src, ctx, attachments, 15, 23)
		return
	}
	headings := cached.headings
	rightTOCIdx := -1
	if len(headings) > 0 {
		for idx := range segs {
			if segs[idx].kind == segTOC && segs[idx].tocAlign == ">" {
				rightTOCIdx = idx
				break
			}
		}
	}
	wideEnough := v.PageBounds().Width >= 900
	if state != nil && state.contentWidth > 0 {
		wideEnough = state.contentWidth >= 680
	}
	useRightTOC := rightTOCIdx >= 0 && wideEnough

	renderSegments := func(skipRightTOC bool) {
		col := v.Column().FillWidth().Gap(8)
		if skipRightTOC {
			col = col.Basis(0).Grow(1)
		}
		col.Children(func() {
			usedPrimary := false
			for idx := range segs {
				if skipRightTOC && idx == rightTOCIdx {
					continue
				}
				seg := &segs[idx]
				segID := fmt.Sprintf("%s#%d", id, idx)
				switch seg.kind {
				case segTable:
					m.renderBorderedTable(state, segID, seg, ctx, attachments)
				case segTOC:
					m.renderTOCCard(state, headings, seg.tocAlign == ">")
				case segHeading:
					hdIdx := seg.headingIdx
					hdAnchor := seg.headingAnchor
					hBox := v.Column().FillWidth()
					if state.highlightHeadingIdx == hdIdx && hdIdx >= 0 {
						hBox = hBox.Background(theme.Blue).Border(1, theme.Accent).Radius(6).PadX(8).PadY(4)
					}
					hBox.Children(func() {
						m.richBlock(state, segID, seg.text, ctx, attachments, 15, 23)
					})
					if onHeading != nil {
						onHeading(headingBoxRef{idx: hdIdx, anchor: hdAnchor, box: hBox})
					}
				case segCollapse:
					if state.openCollapses == nil {
						state.openCollapses = make(map[string]bool)
					}
					isOpen := state.openCollapses[segID]
					v.Column().FillWidth().Background(theme.Faint).Border(1, theme.Border).Radius(7).PadX(10).PadY(6).Gap(6).Children(func() {
						arrow := "▸"
						if isOpen {
							arrow = "▾"
						}
						if components.Hand(components.LabelButton(arrow+" "+seg.collapseTitle, "折叠 "+seg.collapseTitle).Ghost().Height(26).PadX(4)).Clicked() {
							state.openCollapses[segID] = !isOpen
						}
						if isOpen {
							m.rich(state, segID+"-body", seg.collapseBody, ctx, attachments)
						}
					})
				default:
					if !usedPrimary {
						segID = id
						usedPrimary = true
					}
					m.renderTextWithBranchMRs(state, segID, seg.text, ctx, attachments, 15, 23)
				}
			}
		})
	}

	if useRightTOC {
		v.Row().FillWidth().Items(v.Start).Gap(16).Children(func() {
			renderSegments(true)
			v.Column().Width(216).Shrink(0).Children(func() {
				m.renderTOCCard(state, headings, true)
			})
		})
	} else {
		renderSegments(false)
	}
	if id != "Wiki" {
		for _, a := range attachments {
			if a.Kind() == "video" && a.Filename != "" && (strings.Contains(src, a.Filename) || strings.Contains(src, url.PathEscape(a.Filename))) {
				body(a.Filename)
				m.media(state, a)
			}
		}
	}
}

func (m *model) richBlock(state *tabViewState, id, src string, ctx richContext, attachments []r.Attachment, fontSize, lineHeight float32) {
	ck := ctx.key() + "|" + strconv.Itoa(int(fontSize))
	doc := state.read.docs[id]
	if doc == nil {
		m.localBitmapSeq++
		seed := m.localBitmapSeq
		doc = &richDocument{
			State: md.State{
				Source: markupWithContext(src, ctx),
				Style:  md.Style{Size: fontSize, LineHeight: lineHeight, FillTables: true, Highlight: highlightCodeLine},
				Look:   richMarkdownLook(theme.GfxTheme()),
			},
			ctxKey:         ck,
			rawSrc:         src,
			images:         make(map[int]bool),
			attachments:    attachments,
			localBitMap:    make(map[string]gfx.Bitmap),
			localDecoding:  make(map[string]bool),
			localImgs:      ctx.localImages,
			localVer:       ctx.localVer,
			colorSpans:     extractColorSpans(src),
			underlineSpans: extractUnderlineSpans(src),
			dimmedSpans:    extractDimmedLinkLabels(src, ctx),
			mentionSpans:   extractMentionSpans(src, ctx.userLogins),
			headings:       extractHeadings(src),
			issueRefs:      ctx.issueRefs,
			userLogins:     ctx.userLogins,
			imgHitSeed:     seed,
		}
		doc.Style.Image = func(dest string) (gfx.Bitmap, bool) {
			if a, ok := inlineImage(dest, m.Base, doc.attachments); ok {
				doc.images[a.ID] = true
				_ = m.previewFor(state, a)
				return m.cachedMediaBitmap(a.ID)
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
				if doc.localDecoding[cacheKey] {
					return gfx.Bitmap{}, false
				}
				for fname, raw := range doc.localImgs {
					if strings.EqualFold(fname, name) && len(raw) > 0 {
						if m.updates != nil && m.updates.post != nil {
							if doc.localDecoding == nil {
								doc.localDecoding = make(map[string]bool)
							}
							doc.localDecoding[cacheKey] = true
							ver := doc.localVer
							rawCopy := append([]byte(nil), raw...)
							post := m.updates.post
							go func() {
								bm, err := decodePicture(rawCopy)
								post(func() {
									delete(doc.localDecoding, cacheKey)
									if err != nil || doc.localVer != ver || bm.Width <= 0 {
										return
									}
									m.localBitmapSeq++
									bm.ID = (1 << 60) | m.localBitmapSeq
									bm.Version = 1
									doc.localBitMap[cacheKey] = bm
									doc.overlayValid = false
									doc.Relayout()
								})
							}()
							return gfx.Bitmap{}, false
						}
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
				clearNoteHighlight(state)
				doc.downLink, doc.downOnLink = doc.LinkIndex(event.Target)
				doc.moved = false
				doc.press = gfx.Point{X: event.X, Y: event.Y}
				res := doc.sel.PointerWithText(event, at, textOf)
				doc.Selection = doc.sel.In(0)
				return gfx.EventResult{Handled: true, Repaint: res.Changed || true, Focus: focusID}
			case gfx.PointerMove:
				prevHover, prevID := doc.hoveringLink, doc.hoverLinkID
				nextHover, nextID := false, 0
				nextTarget := gfx.ID{}
				if li, isLink := doc.LinkIndex(event.Target); isLink {
					if issueID, ok := parseIssueIDFromURL(doc.Link(li)); ok {
						nextHover, nextID = true, issueID
						nextTarget = event.Target
						doc.hoverAnchor = gfx.Rect{X: event.X, Y: event.Y - 6, Width: 1, Height: 16}
					}
				}
				doc.hoveringLink = nextHover
				doc.hoverLinkID = nextID
				doc.hoverTarget = nextTarget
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
					m.activateLinkWithState(state, doc.Link(doc.downLink))
				}
				doc.downOnLink = false
				return gfx.EventResult{Handled: res.Handled, Repaint: res.Changed}
			case gfx.PointerExit:
				wasHover := doc.hoveringLink
				doc.hoveringLink = false
				doc.hoverLinkID = 0
				doc.hoverTarget = gfx.ID{}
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
		doc.underlineSpans = extractUnderlineSpans(src)
		doc.dimmedSpans = extractDimmedLinkLabels(src, ctx)
		doc.mentionSpans = extractMentionSpans(src, ctx.userLogins)
		doc.headings = extractHeadings(src)
		doc.issueRefs = ctx.issueRefs
		doc.userLogins = ctx.userLogins
		doc.Look = richMarkdownLook(theme.GfxTheme())
		if doc.localVer != ctx.localVer {
			doc.localVer = ctx.localVer
			doc.localImgs = ctx.localImages
			clear(doc.localBitMap)
			clear(doc.localDecoding)
		}
		doc.Source = markupWithContext(src, ctx)
		doc.overlayValid = false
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
		paintImageCursorHits(d, doc)
		if doc.hoveringLink && doc.hoverLinkID > 0 {
			if !doc.hoverTarget.IsZero() && d.Canvas.Hovered() != doc.hoverTarget {
				doc.hoveringLink = false
				doc.hoverLinkID = 0
				doc.hoverTarget = gfx.ID{}
			} else if d.Theme != nil && d.Frame != nil {
				paintIssueHoverCard(d, doc)
			}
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
	if ctx.onDoc != nil {
		ctx.onDoc(doc)
	}
	if id != "Wiki" && !strings.Contains(id, "#") {
		for _, a := range attachments {
			if doc.images[a.ID] {
				p := state.read.previews[a.ID]
				_, hasBitmap := m.cachedMediaBitmap(a.ID)
				if p != nil && !p.busy && !hasBitmap {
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
