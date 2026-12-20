package ui

import (
	"math"
	"testing"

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
