package ui

import (
	"fmt"
	"slices"
	"strings"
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
	return markupWithContext(src, richContext{allowMarkdown: enableMarkdownSyntax})
}

func markupWithContext(src string, ctx richContext) string {
	if !ctx.allowMarkdown {
		return markupTextileOnly(src, ctx)
	}
	return markupWithMarkdown(src, ctx)
}

// Each level has its own ordinal, retained across nested bullet items.
func nextListCounts(counts []int, marker string) []int {
	depth := len(marker)
	if depth < len(counts) {
		counts = counts[:depth]
	}
	for len(counts) < depth {
		counts = append(counts, 0)
	}
	if marker[depth-1] == '#' {
		counts[depth-1]++
	} else {
		counts[depth-1] = 0
	}
	return counts
}

func markupTextileOnly(src string, ctx richContext) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	preDepth := 0
	preLang := ""
	var preLines []string
	olCounts := slices.Clone(ctx.listStart)
	// Reuse identical inline conversions only within this immutable document.
	var inlineCache map[string]string
	if len(lines) >= 32 {
		inlineCache = make(map[string]string)
	}
	inline := func(line string) string {
		if val, ok := inlineCache[line]; ok {
			return val
		}
		val := transformTextileInline(line, ctx)
		if inlineCache != nil && len(inlineCache) < 512 {
			inlineCache[line] = val
		}
		return val
	}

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
			out = append(out, strings.Repeat("#", int(h[1][0]-'0'))+" "+inline(line[len(h[0]):]))
			continue
		}
		if strings.HasPrefix(line, "bq. ") {
			olCounts = nil
			out = append(out, "> "+inline(line[4:]))
			continue
		}
		if qm := textileQuote.FindStringSubmatch(line); qm != nil {
			olCounts = nil
			depth := len(qm[1])
			prefix := strings.Repeat("> ", depth)
			out = append(out, prefix+inline(qm[2]))
			continue
		}
		if fm := textileFNDef.FindStringSubmatch(line); fm != nil {
			olCounts = nil
			out = append(out, fmt.Sprintf("**[%s]** %s", fm[1], inline(fm[2])))
			continue
		}
		if mm := textileMixed.FindStringSubmatch(line); mm != nil {
			marker := mm[1]
			depth := len(marker)
			olCounts = nextListCounts(olCounts, marker)
			indent := strings.Repeat("  ", depth-1)
			bullet := "- "
			if n := olCounts[depth-1]; n > 0 {
				bullet = fmt.Sprintf("%d. ", n)
			}
			out = append(out, indent+bullet+inline(mm[2]))
			continue
		}
		olCounts = nil
		converted := inline(line)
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
