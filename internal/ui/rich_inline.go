package ui

import (
	"fmt"
	"strconv"
	"strings"
)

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
	if strings.Contains(chunk, "%{") {
		chunk = textileSpan.ReplaceAllString(chunk, "$2")
	}
	// 占位符保护已转换的 Textile 强调语法及 <notextile> 字面量，避免后续转义误伤
	var placeholders []string
	stash := func(mdFrag string) string {
		key := fmt.Sprintf("\x00TX%d\x00", len(placeholders))
		placeholders = append(placeholders, mdFrag)
		return key
	}
	// 先把 <notextile> 替换为临时占位符，再对其他强调语法替换，最后统一还原占位符
	// 注意：若粗体/斜体内部包含占位符，还原时先还原外层再递归还原内层
	if strings.Contains(chunk, "<") {
		chunk = notextileRe.ReplaceAllStringFunc(chunk, func(m string) string {
			sm := notextileRe.FindStringSubmatch(m)
			if sm == nil {
				return m
			}
			return stash(escapeMarkdownInlinePlain(sm[1]))
		})
	}
	if strings.Contains(chunk, "_*") {
		chunk = textileBoldIt.ReplaceAllStringFunc(chunk, func(m string) string {
			sm := textileBoldIt.FindStringSubmatch(m)
			if sm == nil {
				return m
			}
			return sm[1] + stash("***"+escapeMarkdownInlinePlain(sm[2])+"***") + sm[3]
		})
	}
	if strings.Contains(chunk, "*_") {
		chunk = textileItBold.ReplaceAllStringFunc(chunk, func(m string) string {
			sm := textileItBold.FindStringSubmatch(m)
			if sm == nil {
				return m
			}
			return sm[1] + stash("***"+escapeMarkdownInlinePlain(sm[2])+"***") + sm[3]
		})
	}
	if strings.Contains(chunk, "*") {
		chunk = textileBold.ReplaceAllStringFunc(chunk, func(m string) string {
			sm := textileBold.FindStringSubmatch(m)
			if sm == nil || strings.HasPrefix(sm[2], "*") || strings.HasSuffix(sm[2], "*") {
				return m
			}
			return sm[1] + stash("**"+escapeMarkdownInlinePlain(sm[2])+"**") + sm[3]
		})
	}
	if strings.Contains(chunk, "_") {
		chunk = textileItalic.ReplaceAllStringFunc(chunk, func(m string) string {
			sm := textileItalic.FindStringSubmatch(m)
			if sm == nil || strings.HasPrefix(sm[2], "_") || strings.HasSuffix(sm[2], "_") {
				return m
			}
			return sm[1] + stash("*"+escapeMarkdownInlinePlain(sm[2])+"*") + sm[3]
		})
	}
	if strings.Contains(chunk, "-") {
		chunk = textileStrike.ReplaceAllStringFunc(chunk, func(m string) string {
			sm := textileStrike.FindStringSubmatch(m)
			if sm == nil {
				return m
			}
			return sm[1] + stash("~~"+escapeMarkdownInlinePlain(sm[2])+"~~") + sm[3]
		})
	}
	if strings.Contains(chunk, "+") {
		chunk = textileUnder.ReplaceAllStringFunc(chunk, func(m string) string {
			sm := textileUnder.FindStringSubmatch(m)
			if sm == nil {
				return m
			}
			return sm[1] + escapeMarkdownInlinePlain(sm[2]) + sm[3]
		})
	}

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
		if line[i] == '<' && len(line)-i >= len("<notextile>") && strings.EqualFold(line[i:i+len("<notextile>")], "<notextile>") {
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
		if next == i {
			b.WriteByte(s[i])
			i++
			continue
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
