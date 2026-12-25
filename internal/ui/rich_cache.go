package ui

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	r "reddesk/internal/redmine"
)

// Retain only fields used by Textile links and status cells.
type renderedIssueRef struct {
	Tracker, Subject, Status string
	Closed, Present          bool
}

// Keep the structural parse across unrelated updates to the session reference map.
func (m *model) parsedDocument(rd *reading, id, src string, ctx richContext) *parsedRichCache {
	rd.touch(id)
	if rd.parsed == nil {
		rd.parsed = make(map[string]*parsedRichCache)
	}
	c := rd.parsed[id]
	fresh := c == nil || c.src != src || c.allowMarkdown != ctx.allowMarkdown
	if fresh {
		c = &parsedRichCache{
			src: src, allowMarkdown: ctx.allowMarkdown,
			splitHeadings: id == "Wiki" || id == "描述" || strings.HasPrefix(id, "评论 ") || strings.Contains(strings.ToLower(src), "toc}}"),
			mentions:      strings.Contains(src, "@"),
		}
		c.visible = visibleTextile(src)
		c.refIDs = extractIssueRefIDs(c.visible, ctx.allowMarkdown)
		c.refs = make([]renderedIssueRef, len(c.refIDs))
		rd.parsed[id] = c
	} else if c.issueRefVer == ctx.issueRefVer && c.refsCount == len(ctx.issueRefs) {
		return c
	}
	src = c.visible
	c.issueRefVer, c.refsCount = ctx.issueRefVer, len(ctx.issueRefs)
	changed := fresh
	for i, ref := range c.refIDs {
		brief, ok := ctx.issueRefs[ref]
		if b := (renderedIssueRef{brief.Tracker, brief.Subject, brief.Status, brief.Closed, ok}); b != c.refs[i] {
			changed = true
			c.refs[i] = b
		}
	}
	if !changed {
		return c
	}
	c.contentVersion = ctx.issueRefVer
	if len(c.refIDs) > 0 {
		delay := time.Duration(0)
		if strings.HasPrefix(id, "编辑器预览-") {
			delay = 350 * time.Millisecond
		}
		m.EnsureIssueRefs(c.refIDs, delay)
	}
	if fresh || strings.Contains(src, "|") {
		c.segs = splitRichSegmentsFull(src, ctx.allowMarkdown, c.splitHeadings, ctx.issueRefs)
	}
	if fresh && !(len(c.segs) == 1 && c.segs[0].kind == segText) {
		c.headings = extractHeadings(src)
	}
	return c
}

type documentText struct {
	source                      string
	colors                      []richColorSpan
	underline, dimmed, mentions []string
	headings                    []tocHeading
}

func parseDocumentText(src string, ctx richContext) documentText {
	return documentText{
		source:    markupWithContext(src, ctx),
		colors:    extractColorSpans(src),
		underline: extractUnderlineSpans(src),
		dimmed:    extractDimmedLinkLabels(src, ctx),
		mentions:  extractMentionSpans(src, ctx.userLogins),
		headings:  extractHeadings(src),
	}
}

func (doc *richDocument) applyText(t documentText) {
	doc.inlineWidth = 0
	doc.Source = t.source
	doc.colorSpans, doc.underlineSpans, doc.dimmedSpans = t.colors, t.underline, t.dimmed
	doc.mentionSpans, doc.headings = t.mentions, t.headings
	doc.overlayValid = false
	doc.Relayout()
}

// Copy only potential #ID references in this block. Check the final hash
// of both #ID and ##ID, including issue macros and note anchors. The parser
// still decides which candidates are actual links.
func (ctx richContext) workerSnapshot(src string) richContext {
	ctx.onDoc = nil
	ctx.onHeading = nil
	ctx.localImages = nil
	ctx.attachments = slices.Clone(ctx.attachments)
	ctx.branchMRs = maps.Clone(ctx.branchMRs)
	if strings.Contains(src, "@") {
		ctx.userLogins = maps.Clone(ctx.userLogins)
	} else {
		ctx.userLogins = nil
	}
	refs := ctx.issueRefs
	ctx.issueRefs = nil
	for len(refs) > 0 {
		i := strings.IndexByte(src, '#')
		if i < 0 {
			break
		}
		candidate := src[i:]
		src = candidate[1:]
		if len(src) == 0 || src[0] < '1' || src[0] > '9' {
			continue
		}
		_, id, _, _, ok := consumeIssueRef(candidate, 0)
		if !ok {
			continue
		}
		if brief, found := refs[id]; found {
			if ctx.issueRefs == nil {
				ctx.issueRefs = make(map[int]r.IssueBrief)
			}
			ctx.issueRefs[id] = brief
		}
	}
	return ctx
}

var parseSlots = make(chan struct{}, 2)

// Only immutable input reaches workers. Viva state stays on the window thread.
func (m *model) prepareDocument(state *tabViewState, doc *richDocument, src string, ctx richContext) {
	if doc.parseCancel != nil {
		doc.parseCancel()
		doc.parseCancel = nil
	}
	doc.parseSeq++
	if len(src) < 8192 || state.read.ctx == nil || m.updates == nil || m.updates.post == nil {
		doc.applyText(parseDocumentText(src, ctx))
		return
	}
	ctx = ctx.workerSnapshot(src)
	task, cancel := context.WithCancel(state.read.ctx)
	doc.parseCancel = cancel
	seq, post := doc.parseSeq, m.updates.post
	go func() {
		select {
		case parseSlots <- struct{}{}:
		case <-task.Done():
			return
		}
		defer func() { <-parseSlots }()
		if task.Err() != nil {
			return
		}
		parsed := parseDocumentText(src, ctx)
		if task.Err() != nil {
			return
		}
		post(func() {
			if task.Err() != nil || doc.parseSeq != seq {
				return
			}
			doc.applyText(parsed)
			cancel()
			doc.parseCancel = nil
		})
	}()
}

// Once a reading view grows large, retain only the documents declared in
// the current frame (including overscan). Height estimates live separately.
func (rd *reading) beginFrame() {
	if rd.used == nil && (len(rd.docs) > 64 || len(rd.parsed) > 64 || len(rd.branches) > 64 || rd.hasLocalImages) {
		rd.used = make(map[string]bool)
	}
	clear(rd.used)
}

func (rd *reading) touch(id string) {
	if rd.used != nil {
		rd.used[id] = true
	}
}

func (rd *reading) endFrame() {
	rd.selection.finishFrame()
	if rd.used == nil {
		return
	}
	for id, doc := range rd.docs {
		if !rd.used[id] {
			if doc.parseCancel != nil {
				doc.parseCancel()
			}
			delete(rd.docs, id)
		}
	}
	for id := range rd.parsed {
		if !rd.used[id] {
			delete(rd.parsed, id)
		}
	}
	for id := range rd.branches {
		if !rd.used[id] {
			delete(rd.branches, id)
		}
	}
}
