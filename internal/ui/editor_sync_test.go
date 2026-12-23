package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	r "reddesk/internal/redmine"
)

func TestScrollAnchorMappingWithLargeImage(t *testing.T) {
	anchors := []scrollAnchor{
		{editY: 0, previewY: 0},
		{editY: 100, previewY: 120},
		{editY: 120, previewY: 560}, // 中间包含一张 440px 大图
		{editY: 220, previewY: 660},
	}

	assertNear := func(name string, got, want float32) {
		t.Helper()
		if math.Abs(float64(got-want)) > 0.1 {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}

	// 图片前按段线性插值
	assertNear("before img fwd", mapScrollForward(anchors, 50), 60)
	assertNear("before img bwd", mapScrollBackward(anchors, 60), 50)
	// 跨越图片中点平滑过渡到图片中部
	assertNear("across img fwd", mapScrollForward(anchors, 110), 340)
	assertNear("across img bwd", mapScrollBackward(anchors, 340), 110)
	// 图片后精准锚定
	assertNear("after img fwd", mapScrollForward(anchors, 170), 610)
	assertNear("after img bwd", mapScrollBackward(anchors, 610), 170)
	// 两端夹紧无越界
	assertNear("underflow fwd", mapScrollForward(anchors, -20), 0)
	assertNear("overflow fwd", mapScrollForward(anchors, 500), 660)
	assertNear("underflow bwd", mapScrollBackward(anchors, -10), 0)
	assertNear("overflow bwd", mapScrollBackward(anchors, 999), 220)
}

func TestAnchorNeedleSkipsImagesAndSyntax(t *testing.T) {
	cases := []struct {
		raw, want string
	}{
		{"!clipboard-1.png!", ""},
		{"!{width: 300px}foo.jpg!", ""},
		{"|_. col |_. col |", ""},
		{"h2. 复现步骤", "复现步骤"},
		{"* *重要* 提示", "重要 提示"},
		{"<pre><code>", ""},
		{"> 引用文本内容", "引用文本内容"},
		{`查看 "文档说明":https://example.org/doc 细节`, "查看 文档说明 细节"},
		{"前文 !inline.png! 后文", "前文  后文"},
		{"a", ""},
	}
	for _, tc := range cases {
		if got := anchorNeedle(tc.raw); got != tc.want {
			t.Errorf("anchorNeedle(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestMeasureIssueRowLayoutCompact(t *testing.T) {
	shortRows := []r.Row{
		{ID: 8042, Kind: "Bug", State: "处理中", Priority: "高"},
		{ID: 8031, Kind: "Task", State: "新建", Priority: "普通"},
	}
	shortLayout := measureIssueRowLayoutWithCanvas(shortRows, nil)
	if shortLayout.kindW >= rowBadgeWidth {
		t.Fatalf("expected compact kindW < %v for Bug/Task, got %v", rowBadgeWidth, shortLayout.kindW)
	}
	if shortLayout.prioW >= rowPriorityWidth {
		t.Fatalf("expected compact prioW < %v for 高/普通, got %v", rowPriorityWidth, shortLayout.prioW)
	}

	longRows := []r.Row{
		{ID: 167209, Kind: "Feature", State: "已解决", Priority: "Immediate"},
	}
	longLayout := measureIssueRowLayoutWithCanvas(longRows, nil)
	if longLayout.kindW > baseShortTrackerWidth(nil) {
		t.Fatalf("expected long tracker NOT to widen shared kindW: base=%v long=%+v", baseShortTrackerWidth(nil), longLayout)
	}
	if longLayout.prioW <= shortLayout.prioW {
		t.Fatalf("expected longer priority to widen prioW: short=%+v long=%+v", shortLayout, longLayout)
	}
}

func TestQuickJumpCorridorTight(t *testing.T) {
	anchor := gfx.Rect{X: 900, Y: 7, Width: 28, Height: 28}
	panel := gfx.Rect{X: 660, Y: 43, Width: 268, Height: 90}
	if !pointInQuickJumpCorridor(gfx.Point{X: 914, Y: 20}, anchor, panel) {
		t.Fatal("anchor center should be in corridor")
	}
	if !pointInQuickJumpCorridor(gfx.Point{X: 914, Y: 39}, anchor, panel) {
		t.Fatal("vertical bridge under anchor should be in corridor")
	}
	if !pointInQuickJumpCorridor(gfx.Point{X: 780, Y: 80}, anchor, panel) {
		t.Fatal("panel interior should be in corridor")
	}
	// 左侧邻近按钮区域不应误判为走廊
	if pointInQuickJumpCorridor(gfx.Point{X: 720, Y: 20}, anchor, panel) {
		t.Fatal("neighbor area left of anchor should NOT be in corridor")
	}
	if pointInQuickJumpCorridor(gfx.Point{X: 640, Y: 80}, anchor, panel) {
		t.Fatal("outside left of panel should NOT be in corridor")
	}
	if pointInQuickJumpCorridor(gfx.Point{X: 940, Y: 80}, anchor, panel) {
		t.Fatal("outside right of panel should NOT be in corridor")
	}
}

func TestUserInitialsChineseSurname(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"TEAM-A 张明", "张"},
		{"林舟", "林"},
		{"张三丰", "张"},
		{"alice", "A"},
		{"  ", "?"},
	}
	for _, tc := range cases {
		if got := userInitials(tc.in); got != tc.want {
			t.Errorf("userInitials(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEditorWrapAndPrefixHelpers(t *testing.T) {
	// 未选中：插入符号且光标居中，无占位文字
	got, ss, se := wrapTextAtRunes("你好", 2, 2, "*", "*")
	if got != "你好**" || ss != 3 || se != 3 {
		t.Fatalf("empty wrap: got=%q sel=%d..%d, want %q 3..3", got, ss, se, "你好**")
	}
	// 选中内容：直接包裹选区
	got, ss, se = wrapTextAtRunes("hello world", 6, 11, "*", "*")
	if got != "hello *world*" || ss != 7 || se != 12 {
		t.Fatalf("selection wrap: got=%q sel=%d..%d, want %q 7..12", got, ss, se, "hello *world*")
	}
	// 行首前缀
	got, caret := prefixLinesAtRunes("第一行\n第二行", 4, 4, "h2. ")
	if got != "第一行\nh2. 第二行" || caret != 8 {
		t.Fatalf("line prefix: got=%q caret=%d", got, caret)
	}
}

func TestTableModalOpsAndTextileFormat(t *testing.T) {
	tm := tableModalState{
		hasHeader: true,
		cells:     defaultTableCells(),
		selRow:    1,
		selCol:    0,
	}
	tm.cells[1][0] = "A"
	tm.cells[1][1] = "B|C"
	tm.insertRowBelow()
	if len(tm.cells) != 5 {
		t.Fatalf("expected 5 rows after insertRowBelow, got %d", len(tm.cells))
	}
	tm.insertColRight()
	if tm.colCount() != 5 {
		t.Fatalf("expected 5 cols after insertColRight, got %d", tm.colCount())
	}
	tm.removeCol()
	if tm.colCount() != 4 {
		t.Fatalf("expected 4 cols after removeCol, got %d", tm.colCount())
	}
	tm.undo()
	if tm.colCount() != 5 {
		t.Fatalf("expected 5 cols after undo, got %d", tm.colCount())
	}
	tm.redo()
	if tm.colCount() != 4 {
		t.Fatalf("expected 4 cols after redo, got %d", tm.colCount())
	}
	out := tm.formatTextileTable()
	if !strings.HasPrefix(out, "|_. 标题1|_. 标题2|_. 标题3|_. 标题4|\n") {
		t.Fatalf("unexpected textile table header: %q", out)
	}
	if !strings.Contains(out, "B\\|C") {
		t.Fatalf("expected escaped pipe in table cell, got: %q", out)
	}
}

func TestParseTextileColorAndDimmedStatus(t *testing.T) {
	cases := []struct {
		raw  string
		want gfx.Color
		ok   bool
	}{
		{"color:red", gfx.RGB(220, 38, 38), true},
		{"font-size:14px; color: #0f8", gfx.RGB(0, 255, 136), true},
		{"color:#112233", gfx.RGB(0x11, 0x22, 0x33), true},
		{"color: rgb(10, 20, 30)", gfx.RGB(10, 20, 30), true},
		{"background:yellow", gfx.Color{}, false},
	}
	for _, tc := range cases {
		got, ok := parseTextileColor(tc.raw)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("parseTextileColor(%q) = (%+v, %v), want (%+v, %v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
	for _, st := range []string{"Verified", "Closed", "Rejected", "已关闭", "已验证", "已拒绝"} {
		if !r.IsDimmedIssueStatus(st, false, "") {
			t.Errorf("expected %q to be dimmed", st)
		}
	}
	if r.IsDimmedIssueStatus("处理中", false, "") {
		t.Errorf("expected 处理中 not to be dimmed")
	}
}

func TestCropCircleBitmap(t *testing.T) {
	w, h := 10, 6
	pix := make([]byte, w*h*4)
	for i := 0; i < len(pix); i += 4 {
		// BGRA: 蓝色=200, 绿色=100, 红色=50, 透明度=255
		pix[i], pix[i+1], pix[i+2], pix[i+3] = 200, 100, 50, 255
	}
	out, ok := cropCircleBitmap(gfx.Bitmap{Width: w, Height: h, Stride: w * 4, Pix: pix})
	if !ok || out.Width != 6 || out.Height != 6 || out.Stride != 24 {
		t.Fatalf("unexpected cropped bitmap: ok=%v w=%d h=%d stride=%d", ok, out.Width, out.Height, out.Stride)
	}
	// 中心像素应保留原始 BGRA 与不透明
	ci := (3*out.Width + 3) * 4
	if out.Pix[ci] != 200 || out.Pix[ci+1] != 100 || out.Pix[ci+2] != 50 || out.Pix[ci+3] != 255 {
		t.Fatalf("center pixel corrupted: got BGRA=%v", out.Pix[ci:ci+4])
	}
	// 四个角像素应透明
	for _, corner := range [][2]int{{0, 0}, {5, 0}, {0, 5}, {5, 5}} {
		idx := (corner[1]*out.Width + corner[0]) * 4
		if out.Pix[idx+3] != 0 {
			t.Fatalf("corner %v expected alpha=0, got %d", corner, out.Pix[idx+3])
		}
	}
}

func TestMeasureCompactRelLayoutLongAssignee(t *testing.T) {
	shortItems := []compactRelItem{{tracker: "Bug", id: 1, status: "新建", assignee: "林舟"}}
	longName := "DEV-TEAM-A 欧阳长名字"
	longItems := []compactRelItem{{tracker: "Bug", id: 1, status: "新建", assignee: longName}}

	shortLayout := measureCompactRelLayoutWithCanvas(shortItems, nil)
	longLayout := measureCompactRelLayoutWithCanvas(longItems, nil)
	if longLayout.ownerW <= shortLayout.ownerW || longLayout.ownerW <= 120 {
		t.Fatalf("expected long assignee column to expand without truncation at 96: short=%v long=%v", shortLayout.ownerW, longLayout.ownerW)
	}
}

func TestTabStripScrollDirection(t *testing.T) {
	strip := newTabStrip()
	strip.maxOffset = 300
	strip.offset = 50
	// 向下滚轮（DeltaY > 0）应向右滚动（offset 增大）
	res := strip.scroll(gfx.ScrollEvent{DeltaY: 40})
	if !res.Handled || strip.offset != 90 {
		t.Fatalf("expected downward wheel to scroll right (offset 50->90), got offset=%v res=%+v", strip.offset, res)
	}
	// 向上滚轮（DeltaY < 0）应向左滚动（offset 减小）
	res = strip.scroll(gfx.ScrollEvent{DeltaY: -30})
	if !res.Handled || strip.offset != 60 {
		t.Fatalf("expected upward wheel to scroll left (offset 90->60), got offset=%v res=%+v", strip.offset, res)
	}
	// 超出最大偏移应夹紧到 maxOffset
	strip.scroll(gfx.ScrollEvent{DeltaY: 1000})
	if strip.offset != 300 {
		t.Fatalf("expected offset clamped to 300, got %v", strip.offset)
	}
	if !strip.canScrollLeft() || strip.canScrollRight() {
		t.Fatalf("expected left arrow only at right end: offset=%v max=%v", strip.offset, strip.maxOffset)
	}
	strip.scrollBy(-300)
	if strip.canScrollLeft() || !strip.canScrollRight() {
		t.Fatalf("expected right arrow only at left end: offset=%v max=%v", strip.offset, strip.maxOffset)
	}
}

func TestTrimTrailingURLPunct(t *testing.T) {
	cases := []struct {
		raw, clean, trail string
	}{
		{"https://example.org/demo/-/merge_requests/1024）", "https://example.org/demo/-/merge_requests/1024", "）"},
		{"https://example.org/wiki/Foo_(bar))", "https://example.org/wiki/Foo_(bar)", ")"},
		{"https://example.org/wiki/Foo_(bar)。", "https://example.org/wiki/Foo_(bar)", "。"},
		{"https://example.org/a/b.", "https://example.org/a/b", "."},
	}
	for _, tc := range cases {
		c, tr := trimTrailingURLPunct(tc.raw)
		if c != tc.clean || tr != tc.trail {
			t.Errorf("trimTrailingURLPunct(%q) = (%q, %q), want (%q, %q)", tc.raw, c, tr, tc.clean, tc.trail)
		}
	}
}

func TestHighlightCodeLine(t *testing.T) {
	if runs := highlightCodeLine("shell", `echo "hello" --flag # comment`, nil); len(runs) < 3 {
		t.Fatalf("expected shell syntax runs >= 3, got %+v", runs)
	}
	if runs := highlightCodeLine("go", `func main() { return 42 // ok }`, nil); len(runs) < 4 {
		t.Fatalf("expected go syntax runs >= 4, got %+v", runs)
	}
	if runs := highlightCodeLine("json", `{"key": true, "num": 1}`, nil); len(runs) < 3 {
		t.Fatalf("expected json syntax runs >= 3, got %+v", runs)
	}
	if runs := highlightCodeLine("diff", `+added line`, nil); len(runs) != 1 {
		t.Fatalf("expected diff added run, got %+v", runs)
	}
}

func TestMentionParsing(t *testing.T) {
	logins := map[string]string{
		"alice": "DEV-GZ-A 艾丽丝",
	}
	got := extractMentionSpans("请 @alice 和 @bob 确认，忽略 mail@example.org 和 @code@", logins)
	if len(got) != 2 || got[0] != "@DEV-GZ-A 艾丽丝" || got[1] != "@bob" {
		t.Fatalf("unexpected mentions: %v", got)
	}
}

func TestConsecutiveAndPathInlineCode(t *testing.T) {
	ctx := richContext{
		baseURL: "https://example.invalid/redmine",
		userLogins: map[string]string{
			"linzhou": "TEAM-A 林舟",
		},
	}
	src := "@fn_a()@、@fn_b()@、@fn_c()@。RPC 和 @jsonrpc.d@，路径 @src/demo_test/item_test.cpp@，以及 @linzhou 复核（\"MR !1024\":https://example.org/demo/-/merge_requests/1024）已完成。"
	out := markupWithContext(src, ctx)
	for _, want := range []string{
		"`fn_a()`",
		"`fn_b()`",
		"`fn_c()`",
		"`jsonrpc.d`",
		"`src/demo_test/item_test.cpp`",
		"@TEAM-A 林舟",
		"[MR !1024](https://example.org/demo/-/merge_requests/1024)）已完成",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "~~") {
		t.Fatalf("unexpected strikethrough from hyphen in mention display name: %s", out)
	}
}

func TestSplitRichSegmentsAndJournalTranslation(t *testing.T) {
	src := "前文\n|_. 列A |_. 列B |\n| 1 | 2 |\n后文"
	segs := splitRichSegments(src, false)
	if len(segs) != 3 || segs[0].kind != segText || segs[1].kind != segTable || segs[2].kind != segText {
		t.Fatalf("unexpected rich segments: %+v", segs)
	}
	if len(segs[1].tableRows) != 2 || len(segs[1].tableRows[0]) != 2 {
		t.Fatalf("unexpected table shape: %+v", segs[1].tableRows)
	}
	if label := journalFieldLabel(&r.Issue{}, "attr", "tag_list", nil); label != "标签" {
		t.Fatalf("expected 标签, got %q", label)
	}
	if label := journalFieldLabel(&r.Issue{}, "attr", "due_date", nil); label != "计划完成日期" {
		t.Fatalf("expected 计划完成日期, got %q", label)
	}
}

func TestParseQuickJumpAndDefaultCollapse(t *testing.T) {
	cases := []struct {
		in   string
		id   int
		note int
		ok   bool
	}{
		{"12345", 12345, 0, true},
		{"#12345", 12345, 0, true},
		{"##12345", 12345, 0, true},
		{"#12345#note-19", 12345, 19, true},
		{"12345#note-7", 12345, 7, true},
		{"abc", 0, 0, false},
		{"", 0, 0, false},
	}
	for _, tc := range cases {
		id, note, ok := parseQuickJump(tc.in)
		if ok != tc.ok || id != tc.id || note != tc.note {
			t.Errorf("parseQuickJump(%q) = (%d, %d, %v), want (%d, %d, %v)", tc.in, id, note, ok, tc.id, tc.note, tc.ok)
		}
	}
	if defaultSectionOpen(0) || !defaultSectionOpen(1) || !defaultSectionOpen(5) || defaultSectionOpen(6) {
		t.Fatalf("expected 0 collapsed, 1..5 open, >5 collapsed")
	}
}

func TestEditorPasteAtCaretAndUndoSemantics(t *testing.T) {
	txt := "第一行\n第二行"
	st := &editorSyncState{}
	syncFieldWithText(st, &txt)
	ed := ensureFieldEditor(st)
	if ed == nil {
		t.Fatal("expected initialized editor")
	}
	if ed.CanUndo() {
		t.Fatal("initial load must clear undo history")
	}
	if ed.Undo() || txt != "第一行\n第二行" || ed.String() != "第一行\n第二行" {
		t.Fatalf("undo with no edits must not clear text: %q", ed.String())
	}

	// 将光标移到 "第一行\n" 之后（中间位置，非文末）并粘贴图片
	caret := len([]rune("第一行\n"))
	ed.SetSelection(text.Range{Start: caret, End: caret})
	pasteSnippetAtCaret(st, &txt, "!clipboard-1.png!")
	want := "第一行\n!clipboard-1.png!第二行"
	if txt != want || ed.String() != want {
		t.Fatalf("paste at caret got %q (ed=%q), want %q", txt, ed.String(), want)
	}

	// 撤销粘贴图片：恢复原文本且不触发全选
	if !ed.Undo() {
		t.Fatal("expected undo after paste to succeed")
	}
	syncFieldWithText(st, &txt)
	if txt != "第一行\n第二行" || ed.String() != "第一行\n第二行" {
		t.Fatalf("undo paste got %q, want %q", txt, "第一行\n第二行")
	}
	if sel := ed.Selection(); sel.Start != sel.End {
		t.Fatalf("undo paste must not select all text, got selection %+v", sel)
	}
	// 再次撤销应为 no-op，不能清空全文
	if ed.Undo() || ed.String() != "第一行\n第二行" {
		t.Fatalf("second undo must be no-op, got %q", ed.String())
	}

	// 选中 "第二行" 做工具栏包裹，撤销应只还原该选区而非全选全文
	s := len([]rune("第一行\n"))
	e := len([]rune("第一行\n第二行"))
	ed.SetSelection(text.Range{Start: s, End: e})
	applyEditorInlineWrap(st, &txt, "*", "*")
	if txt != "第一行\n*第二行*" {
		t.Fatalf("wrap got %q, want %q", txt, "第一行\n*第二行*")
	}
	if !ed.Undo() {
		t.Fatal("expected undo after wrap to succeed")
	}
	syncFieldWithText(st, &txt)
	if txt != "第一行\n第二行" {
		t.Fatalf("undo wrap got %q, want %q", txt, "第一行\n第二行")
	}
	if sel := ed.Selection(); sel.Start != s || sel.End != e {
		t.Fatalf("undo wrap selection got %+v, want %d..%d", sel, s, e)
	}
}
