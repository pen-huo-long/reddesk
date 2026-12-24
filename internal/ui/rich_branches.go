package ui

import (
	"fmt"
	"slices"
	"strings"

	v "github.com/vivaui/viva/ui"
	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
)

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
	state.read.touch(segID)
	if state.read.branches == nil {
		state.read.branches = make(map[string]branchCache)
	}
	entry, ok := state.read.branches[segID]
	if !ok || entry.src != src || entry.version != ctx.branchMRVer {
		entry = branchCache{src, ctx.branchMRVer, splitBranchChunks(src, ctx.branchMRs)}
		state.read.branches[segID] = entry
	}
	chunks := entry.chunks
	if len(chunks) == 0 {
		m.richBlock(state, segID, src, ctx, attachments, fontSize, lineHeight)
		return
	}
	v.Column().FillWidth().Gap(2).Children(func() {
		for idx, ch := range chunks {
			chunkCtx := ctx
			chunkCtx.listStart = ch.listStart
			if !ch.isBranch {
				if strings.TrimSpace(ch.text) == "" {
					continue
				}
				m.richBlock(state, fmt.Sprintf("%s-p%d", segID, idx), ch.text, chunkCtx, attachments, fontSize, lineHeight)
				continue
			}
			v.Flow().FillWidth().Items(v.Center).Gap(5).Children(func() {
				for ti, tok := range ch.tokens {
					if tok.branch == "" {
						if strings.TrimSpace(tok.text) != "" {
							part := chunkCtx
							part.selectionSep = "\n"
							part.branchInline = true
							if ti > 0 {
								part.listStart = nil
								part.selectionSep = tok.text[:len(tok.text)-len(strings.TrimLeft(tok.text, " \t"))]
							}
							m.richBlock(state, fmt.Sprintf("%s-p%d-t%d", segID, idx, ti), tok.text, part, attachments, fontSize, lineHeight)
						}
						continue
					}
					v.Key(fmt.Sprintf("%s-br-%d-%d", segID, idx, ti))
					link := m.renderBranchMRInline(tok.branch, tok.mr, branchMRWidgetLabels{
						linkLabel: fmt.Sprintf("打开正文分支 MR %s (%s-%d-%d)", tok.branch, segID, idx, ti),
						copyLabel: fmt.Sprintf("复制正文分支 %s (%s-%d-%d)", tok.branch, segID, idx, ti),
						pipeLabel: fmt.Sprintf("打开正文分支流水线 %d (%s-%d-%d)", tok.mr.ID, segID, idx, ti),
						tsKey:     fmt.Sprintf("body-br-ts-%s-%d-%d", segID, idx, ti),
					})
					sep := "\n"
					if ti > 0 {
						before := ch.tokens[ti-1].text
						if !strings.HasSuffix(before, "\u200b") {
							sep = before[len(strings.TrimRight(before, " \t")):]
						}
					}
					state.read.selection.include(link, tok.branch, sep)
				}
			})
		}
	})
}

type branchCache struct {
	src     string
	version int
	chunks  []branchChunk
}

type branchChunk struct {
	listStart []int
	isBranch  bool
	text      string
	tokens    []branchLineToken
}

func splitBranchChunks(src string, mrs map[string]gitlab.MergeRequest) []branchChunk {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var chunks []branchChunk
	var buf []string
	var counts, bufStart []int
	flush := func() {
		if len(buf) == 0 {
			return
		}
		chunks = append(chunks, branchChunk{text: strings.Join(buf, "\n"), listStart: bufStart})
		buf = nil
		bufStart = nil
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
			counts = nil
			fence = t[:3]
			buf = append(buf, line)
			continue
		}
		if opens > 0 {
			counts = nil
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
			counts = nil
			inBC = true
			buf = append(buf, line)
			continue
		}
		toks, matched := splitLineBranchTokens(line, mrs)
		var start []int
		if mm := textileMixed.FindStringSubmatch(line); mm != nil {
			if matched || len(buf) == 0 {
				start = slices.Clone(counts)
			}
			counts = nextListCounts(counts, mm[1])
			// A stand-alone MR needs a text run for the list marker.
			if matched && toks[0].text != "" && strings.TrimSpace(toks[0].text) == mm[1] {
				toks[0].text += "\u200b"
			}
		} else {
			counts = nil
		}
		if matched {
			flush()
			chunks = append(chunks, branchChunk{isBranch: true, tokens: toks, listStart: start})
			hasBranch = true
			continue
		}
		if len(buf) == 0 {
			bufStart = start
		}
		buf = append(buf, line)
	}

	if !hasBranch {
		return nil
	}
	flush()
	return chunks
}
