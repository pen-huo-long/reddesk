package ui

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
)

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
