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
	inTable       bool
	onHeading     func(headingBoxRef)
	branchInline  bool
	selectionSep  string
	listStart     []int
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

type richDocument struct {
	md.State
	ctxKey          string
	inlineWidth     float32
	parseCancel     context.CancelFunc
	parseSeq        uint64
	rawSrc          string
	images          map[int]bool
	attachments     []r.Attachment
	localBitMap     map[string]int
	localGeneration uint64
	localDecoding   map[string]bool
	localImgs       map[string][]byte
	localVer        int
	paintY          float32
	controlID       gfx.ID
	menuOpen        bool
	menuAt          gfx.Rect
	downOnLink      bool
	downLink        int
	moved           bool
	press           gfx.Point
	colorSpans      []richColorSpan
	underlineSpans  []string
	dimmedSpans     []string
	mentionSpans    []string
	headings        []tocHeading
	issueRefs       map[int]r.IssueBrief
	userLogins      map[string]string
	hoveringLink    bool
	hoverLinkID     int
	hoverTarget     gfx.ID
	hoverAnchor     gfx.Rect
	imgHitSeed      uint64
	overlayKey      overlayLayoutKey
	overlayValid    bool
	overlayItems    []cachedOverlayItem
}

type headingBoxRef struct {
	idx int
	box v.Box
}

type parsedRichCache struct {
	src            string
	allowMarkdown  bool
	splitHeadings  bool
	issueRefVer    int
	refsCount      int
	refIDs         []int
	refs           []renderedIssueRef
	contentVersion int
	mentions       bool
	segs           []richSegment
	headings       []tocHeading
}

type reading struct {
	selection      richSelection
	ctx            context.Context
	docs           map[string]*richDocument
	used           map[string]bool
	hasLocalImages bool
	parsed         map[string]*parsedRichCache
	branches       map[string]branchCache
	previews       map[int]*preview
	video          *videoFile
	videoID        int
	parent         context.Context
	cancel         context.CancelFunc
}

func (rdr *reading) reset(parent context.Context) {
	if rdr.cancel != nil {
		rdr.cancel()
	}
	*rdr = reading{parent: parent, docs: make(map[string]*richDocument), previews: make(map[int]*preview)}
	if parent != nil {
		rdr.ctx, rdr.cancel = context.WithCancel(parent)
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
				state.jumpHeading(idx)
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

func (m *model) rich(state *tabViewState, id, src string, ctx richContext, attachments []r.Attachment) {
	m.richWithHeadings(state, id, src, ctx, attachments, nil)
}

func (m *model) richWithHeadings(state *tabViewState, id, src string, ctx richContext, attachments []r.Attachment, onHeading func(headingBoxRef)) {
	if state.raw || src == "" {
		body(src)
		return
	}
	ctx.attachments = attachments
	cached := m.parsedDocument(&state.read, id, src, ctx)
	ctx.issueRefVer = cached.contentVersion
	if !cached.mentions {
		ctx.userVer = 0
	}
	segs := cached.segs
	if len(segs) == 1 && segs[0].kind == segText {
		m.renderTextWithBranchMRs(state, id, src, ctx, attachments, 15, 23)
		return
	}
	headings := cached.headings
	if page := state.pageHeadings[id]; len(page) > 0 {
		headings = page
	}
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
					hdAnchor := ""
					if page := state.pageHeadings[id]; hdIdx >= 0 && hdIdx < len(page) {
						hdAnchor = page[hdIdx].anchor
						hdIdx = page[hdIdx].index
					}
					hBox := v.Column().FillWidth()
					if state.highlightHeadingIdx == hdIdx && hdIdx >= 0 {
						hBox = hBox.Background(theme.Blue).Border(1, theme.Accent).Radius(6).PadX(8).PadY(4)
					}
					if hdAnchor != "" {
						hBox = hBox.PadRight(22).DrawOver(func(d *v.DrawContext) { m.paintAnchor(d, state.read.docs[segID], hdAnchor) })
					}
					hBox.Children(func() {
						m.richBlock(state, segID, seg.text, ctx, attachments, 15, 23)
					})
					if onHeading != nil {
						onHeading(headingBoxRef{idx: hdIdx, box: hBox})
					}
				case segCollapse:
					if state.openCollapses == nil {
						state.openCollapses = make(map[string]bool)
					}
					isOpen := state.openCollapses[segID]
					panel := v.Column().FillWidth().Gap(6)
					if !ctx.inTable {
						panel = panel.Background(theme.Faint).Border(1, theme.Border).Radius(7).PadX(10).PadY(6)
					}
					panel.Children(func() {
						arrow := "▸"
						if isOpen {
							arrow = "▾"
						}
						label := "折叠 " + seg.collapseTitle
						button := v.Button(label).Ghost().Height(26).PadX(4)
						if ctx.inTable {
							button = button.FillWidth().Tooltip(seg.collapseTitle)
						}
						button.Children(func() { v.Text(arrow + " " + seg.collapseTitle).Ellipsis() })
						if components.Hand(button).Clicked() {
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
	if len(ctx.listStart) > 0 {
		ck += fmt.Sprint(ctx.listStart)
	}
	if len(ctx.localImages) > 0 {
		state.read.hasLocalImages = true
	}
	state.read.touch(id)
	doc := state.read.docs[id]
	if doc == nil {
		m.localBitmapSeq++
		seed := m.localBitmapSeq
		doc = &richDocument{
			State: md.State{
				Style: md.Style{Size: fontSize, LineHeight: lineHeight, FillTables: true, Highlight: highlightCodeLine},
				Look:  richMarkdownLook(theme.GfxTheme()),
			},
			ctxKey:        ck,
			rawSrc:        src,
			images:        make(map[int]bool),
			attachments:   attachments,
			localBitMap:   make(map[string]int),
			localDecoding: make(map[string]bool),
			localImgs:     ctx.localImages,
			localVer:      ctx.localVer,
			issueRefs:     ctx.issueRefs,
			userLogins:    ctx.userLogins,
			imgHitSeed:    seed,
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
				if doc.localGeneration != state.enterGen {
					doc.localGeneration = state.enterGen
					for name, id := range doc.localBitMap {
						if _, ok := m.cachedMediaBitmap(id); !ok {
							delete(doc.localBitMap, name)
						}
					}
				}
				if key, ok := doc.localBitMap[cacheKey]; ok {
					return m.cachedMediaBitmap(key)
				}
				if !doc.localDecoding[cacheKey] {
					for fname, raw := range doc.localImgs {
						if strings.EqualFold(fname, name) && len(raw) > 0 {
							m.decodeLocalPreview(state, doc, cacheKey, raw)
							break
						}
					}
				}
			}
			return gfx.Bitmap{}, false
		}
		sel := &state.read.selection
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
				state.selection = v.TextSelectionState{}
				state.headerSelection = v.TextSelectionState{}
				state.breadcrumbSelection = v.TextSelectionState{}
				clearNoteHighlight(state)
				doc.downLink, doc.downOnLink = doc.LinkIndex(event.Target)
				doc.moved = false
				doc.press = gfx.Point{X: event.X, Y: event.Y}
				sel.pointer(event)
				return gfx.EventResult{Handled: true, Repaint: true, Focus: focusID}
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
				if !sel.Dragging() {
					return gfx.EventResult{Repaint: hoverChanged}
				}
				if math.Abs(float64(event.X-doc.press.X)) >= 3 || math.Abs(float64(event.Y-doc.press.Y)) >= 3 {
					doc.moved = true
				}
				res := sel.pointer(event)
				return gfx.EventResult{Handled: res.Handled, Repaint: res.Changed || hoverChanged}
			case gfx.PointerUp:
				if !sel.Dragging() {
					return gfx.EventResult{}
				}
				res := sel.pointer(event)
				if doc.downOnLink && !doc.moved && sel.Empty() {
					m.activateLinkWithState(state, doc.Link(doc.downLink))
				}
				doc.downOnLink = false
				return gfx.EventResult{Handled: res.Handled, Repaint: res.Changed}
			case gfx.PointerExit:
				wasHover := doc.hoveringLink
				doc.hoveringLink = false
				doc.hoverLinkID = 0
				doc.hoverTarget = gfx.ID{}
				if !sel.Dragging() {
					return gfx.EventResult{Repaint: wasHover}
				}
				res := sel.pointer(event)
				doc.downOnLink = false
				return gfx.EventResult{Handled: res.Handled, Repaint: res.Changed || wasHover}
			}
			return gfx.EventResult{}
		}
		doc.Key = func(event gfx.KeyEvent) gfx.EventResult {
			if event.Release {
				return gfx.EventResult{}
			}
			if event.Key == gfx.KeyEscape && !sel.Empty() {
				sel.Clear()
				sel.syncRanges()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		}
		state.read.docs[id] = doc
		m.prepareDocument(state, doc, src, ctx)
	} else if doc.ctxKey != ck || doc.rawSrc != src || len(doc.attachments) != len(attachments) {
		doc.ctxKey = ck
		doc.rawSrc = src
		clear(doc.images)
		doc.attachments = attachments
		doc.issueRefs = ctx.issueRefs
		doc.userLogins = ctx.userLogins
		doc.Look = richMarkdownLook(theme.GfxTheme())
		if doc.localVer != ctx.localVer {
			doc.localVer = ctx.localVer
			doc.localImgs = ctx.localImages
			clear(doc.localBitMap)
			clear(doc.localDecoding)
		}
		m.prepareDocument(state, doc, src, ctx)
	}
	sel := &state.read.selection
	sep := ctx.selectionSep
	if sep == "" && !ctx.branchInline {
		sep = "\n"
	}
	surface := sel.add(doc, src, sep)
	h := max(float32(24), doc.Height())
	imageCount := len(doc.images)
	box := md.View("富文本 "+id, &doc.State).Height(h).Shrink(0)
	if ctx.branchInline && doc.inlineWidth > 0 {
		width := doc.inlineWidth
		if state.contentWidth > 0 {
			width = min(width, state.contentWidth)
		}
		box = box.Width(width)
	} else {
		box = box.FillWidth()
	}
	box = box.HitWith(box.N().ID, "富文本 "+id, gfx.HitOptions{
		Role:   gfx.RoleGroup,
		Cursor: gfx.PointerCursorText,
	}).DrawOver(func(d *v.DrawContext) {
		if surface < len(sel.parts) {
			sel.parts[surface].bounds = d.Rect
		}
		doc.controlID = d.Node.ID
		doc.paintY = d.Rect.Y
		// A Flow needs the natural width, including the list marker, link
		// labels and styled glyphs. Measure the actual typeset line once.
		if ctx.branchInline && doc.inlineWidth == 0 && doc.TextLen() > 0 {
			start, ok := doc.CaretAt(0)
			end, valid := doc.CaretAt(doc.TextLen())
			if ok && valid && start.Y == end.Y && end.X > d.Rect.X {
				doc.inlineWidth = float32(math.Ceil(float64(end.X-d.Rect.X))) + 3
				d.Frame.RequestRelayout()
			}
		}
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
	if box.Shortcut(v.Primary, "c") && !sel.Empty() {
		_ = v.SetClipboardText(sel.copyText())
	}
	if box.Shortcut(v.Primary, "a") {
		sel.selectDoc(doc)
	}
	v.MenuAt(&doc.menuOpen, doc.menuAt, func(menu *v.MenuItems) {
		if menu.Item("复制").Keys(v.Primary, "c").Disabled(sel.Empty()).Clicked() {
			_ = v.SetClipboardText(sel.copyText())
		}
		if menu.Item("全选").Keys(v.Primary, "a").Disabled(doc.TextLen() == 0).Clicked() {
			sel.selectDoc(doc)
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
