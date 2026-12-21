package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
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
	if longLayout.kindW <= shortLayout.kindW || longLayout.prioW <= shortLayout.prioW {
		t.Fatalf("expected longer labels to widen columns: short=%+v long=%+v", shortLayout, longLayout)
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
}
