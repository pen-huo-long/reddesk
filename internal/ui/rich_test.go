package ui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/markdown"

	"reddesk/internal/gitlab"
	r "reddesk/internal/redmine"
	"reddesk/internal/workbench"
)

func TestTextileTableAndLinks(t *testing.T) {
	ctx := richContext{
		baseURL: "https://example.invalid/redmine",
		project: "demo",
		issueRefs: map[int]r.IssueBrief{
			8029: {ID: 8029, Tracker: "Feature", Subject: "增加备份一致性检查", Status: "Open"},
			8042: {ID: 8042, Tracker: "Bug", Subject: "重连后进度未更新", Status: "In Progress"},
			7994: {ID: 7994, Tracker: "Bug", Subject: "事件重复", Status: "Closed", Closed: true},
		},
	}

	// 1. Textile 表格转换（表头、对齐、补列）
	tableSrc := "前文\n|_. 阶段 |_. 状态 |_. 耗时 |\n| 重连检测 |=. 通过 |>. 120ms |\n| 游标同步 |=. 待验证 |\n后文"
	got := markupWithContext(tableSrc, ctx)
	if strings.Contains(got, "|_.") || strings.Contains(got, "|=.") || strings.Contains(got, "|>.") {
		t.Fatalf("textile table modifiers leaked: %s", got)
	}
	var doc markdown.Document
	doc.Parse(got)
	var foundTable bool
	for _, b := range doc.Blocks {
		if b.Kind == markdown.Table {
			foundTable = true
			if b.Columns != 3 {
				t.Fatalf("table columns = %d, want 3", b.Columns)
			}
			cells := doc.Cells(&b)
			if len(cells) != 9 {
				t.Fatalf("table cell count = %d, want 9 (header + 2 padded rows)", len(cells))
			}
			if cells[1].Align != markdown.AlignCenter || cells[2].Align != markdown.AlignRight {
				t.Fatalf("unexpected column alignments: col1=%v col2=%v", cells[1].Align, cells[2].Align)
			}
		}
	}
	if !foundTable {
		t.Fatalf("expected markdown.Table block, got:\n%s", got)
	}

	// 2. 默认纯 Textile 模式屏蔽 Markdown 语法（保留 allowMarkdown 实现）
	mdCases := []struct {
		src, want string
	}{
		{"**md粗体**", `\*\*md粗体\*\*`},
		{"`md代码`", "\\`md代码\\`"},
		{"~~md删除线~~", `\~\~md删除线\~\~`},
		{"[链接](https://other.invalid)", `\[链接\](https://other.invalid)`},
		{"![图](https://other.invalid/a.png)", `!\[图\](https://other.invalid/a.png)`},
		{"### MD三级有序列表", "    1. MD三级有序列表"},
		{"```\n#8042\n```", "\\`\\`\\`\n[Bug #8042](https://example.invalid/redmine/issues/8042)\n\\`\\`\\`"},
	}
	for _, tc := range mdCases {
		if out := markupWithContext(tc.src, ctx); out != tc.want {
			t.Errorf("textile-only mask MD %q:\ngot:  %q\nwant: %q", tc.src, out, tc.want)
		}
	}
	gfm := "| A | B |\n| --- | :---: |\n| 1 | 2 |"
	if out := markupWithContext(gfm, ctx); !strings.Contains(out, "| A | B |\n| --- | --- |\n| --- | :---: |") {
		t.Fatalf("GFM separator should be treated as plain row in textile-only mode: %s", out)
	}

	// allowMarkdown: true 保留原有 MD 兼容实现
	mdCtx := ctx
	mdCtx.allowMarkdown = true
	if gfmOut := markupWithContext(gfm, mdCtx); !strings.Contains(gfmOut, "| --- | :---: |") {
		t.Fatalf("allowMarkdown GFM separator corrupted: %s", gfmOut)
	}
	fenced := "```\n|_. a |_. b |\n#8042 [[Home]]\n```"
	if fencedOut := markupWithContext(fenced, mdCtx); fencedOut != fenced {
		t.Fatalf("allowMarkdown fenced code block modified:\ngot:  %s\nwant: %s", fencedOut, fenced)
	}

	// 3. Wiki 内链五种写法与无上下文兜底
	wikiCases := []struct {
		src, wantLabel, wantDest string
	}{
		{"[[恢复排障手册]]", "恢复排障手册", "https://example.invalid/redmine/projects/demo/wiki/%E6%81%A2%E5%A4%8D%E6%8E%92%E9%9A%9C%E6%89%8B%E5%86%8C"},
		{"[[恢复排障手册|查看手册]]", "查看手册", "https://example.invalid/redmine/projects/demo/wiki/%E6%81%A2%E5%A4%8D%E6%8E%92%E9%9A%9C%E6%89%8B%E5%86%8C"},
		{"[[infra:Runbook]]", "Runbook", "https://example.invalid/redmine/projects/infra/wiki/Runbook"},
		{"[[infra:Runbook|运维手册]]", "运维手册", "https://example.invalid/redmine/projects/infra/wiki/Runbook"},
		{"[[Guide#Intro]]", "Guide", "https://example.invalid/redmine/projects/demo/wiki/Guide#Intro"},
	}
	for _, tc := range wikiCases {
		out := markupWithContext(tc.src, ctx)
		want := "[" + tc.wantLabel + "](" + tc.wantDest + ")"
		if out != want {
			t.Errorf("wiki link %s:\ngot:  %s\nwant: %s", tc.src, out, want)
		}
	}
	if out := markupWithContext("[[NoProj]]", richContext{baseURL: ctx.baseURL}); out != `\[\[NoProj\]\]` {
		t.Errorf("wiki link without project should stay literal, got %s", out)
	}

	// 4. 工单号引用与完整任务渲染（#ID / ##ID / 关闭态删除线 / 防重复 Tracker / #note-N）
	issueCases := []struct {
		src, want string
	}{
		{"详见 #8042。", "详见 [Bug #8042](https://example.invalid/redmine/issues/8042)。"},
		{"详见 Bug #8042。", "详见 Bug [#8042](https://example.invalid/redmine/issues/8042)。"},
		{"详见 ##8029。", "详见 [Feature #8029: 增加备份一致性检查](https://example.invalid/redmine/issues/8029)。"},
		{"已关闭 #7994 与 ##7994", "已关闭 ~~[Bug #7994](https://example.invalid/redmine/issues/7994)~~ 与 ~~[Bug #7994: 事件重复](https://example.invalid/redmine/issues/7994)~~"},
		{"未缓存 #167209 与 ##167209", "未缓存 [#167209](https://example.invalid/redmine/issues/167209) 与 [##167209](https://example.invalid/redmine/issues/167209)"},
		{"定位 #8042#note-19", "定位 [Bug #8042#note-19](https://example.invalid/redmine/issues/8042#note-19)"},
		{"代码 @#8042@ 和 @##167209@ 不转换", "代码 `#8042` 和 `##167209` 不转换"},
		{"###123 不转换", `\###123 不转换`},
		{"路径 /issues/#8042 不转换", "路径 /issues/#8042 不转换"},
		{"裸链接 https://other.invalid/page#8042 不转换", "裸链接 https://other.invalid/page#8042 不转换"},
		{"实体 &#123; 不转换", "实体 &#123; 不转换"},
		{"*%{color:red}填写说明：%*", "**填写说明：**"},
		{"请保留 _斜体_ 与 foo_bar", "请保留 *斜体* 与 foo\\_bar"},
		{"旧版 -废弃项- 与 2026-12-03", "旧版 ~~废弃项~~ 与 2026-12-03"},
		{"高亮 +重点+ 与 C++", "高亮 重点 与 C++"},
		{"# 第一项\n## 子项", "1. 第一项\n  1. 子项"},
		{"* 一项\n** 子项", "- 一项\n  - 子项"},
	}
	for _, tc := range issueCases {
		if out := markupWithContext(tc.src, ctx); out != tc.want {
			t.Errorf("issue ref %q:\ngot:  %q\nwant: %q", tc.src, out, tc.want)
		}
	}
}

func TestTextileAttachment(t *testing.T) {
	const base = "https://example.invalid/redmine"
	attachments := []r.Attachment{
		{ID: 17, Filename: "Progress.png"},
		{ID: 18, Filename: "Progress.png"},
		{ID: 19, Filename: "图 片#1(2).jpg"},
		{ID: 20, Filename: "clipboard-202612021115-udogd.png"},
	}
	for src, want := range map[string]int{
		"!Progress.png!":                                                      18,
		"!{width: 80%}progress.png(进度)!":                                      18,
		"!{width: 334px}.clipboard-202612021115-udogd.png!":                   20,
		"!.clipboard-202612021115-udogd.png!":                                 20,
		"!>(right){width:400px}Progress.png!":                                 18,
		"!attachment:Progress.png!":                                           18,
		"!图 片#1(2).jpg!":                                                      19,
		"!图%20片%231(2).jpg!":                                                  19,
		"!/redmine/attachments/download/17/Progress.png!":                     17,
		"!https://example.invalid/redmine/attachments/thumbnail/17?size=200!": 17,
		"![截图](Progress.png)":                                                 0,
		"!https://other.invalid/Progress.png!":                                0,
		"!/attachments/download/33/Progress.png!":                             0,
	} {
		var doc markdown.Document
		doc.Parse(markup(src))
		var got int
		for _, b := range doc.Blocks {
			for _, span := range doc.Spans(&b) {
				if span.Image != "" {
					a, _ := inlineImage(span.Image, base, attachments)
					got = a.ID
				}
			}
		}
		if got != want {
			t.Errorf("%s -> %s: got %d, want %d", src, markup(src), got, want)
		}
	}
	// allowMarkdown: true 时仍兼容 Markdown 图片 syntax
	var mdDoc markdown.Document
	mdDoc.Parse(markupWithContext("![截图](Progress.png)", richContext{allowMarkdown: true}))
	var mdGot int
	for _, b := range mdDoc.Blocks {
		for _, span := range mdDoc.Spans(&b) {
			if span.Image != "" {
				a, _ := inlineImage(span.Image, base, attachments)
				mdGot = a.ID
			}
		}
	}
	if mdGot != 18 {
		t.Errorf("allowMarkdown image got %d, want 18", mdGot)
	}
}

func TestTextileWikiGuideFeatures(t *testing.T) {
	ctx := richContext{
		baseURL: "https://example.invalid/redmine",
		project: "demo",
		attachments: []r.Attachment{
			{ID: 55, Filename: "file name.zip"},
		},
		issueRefs: map[int]r.IssueBrief{
			100: {ID: 100, Tracker: "Bug", Subject: "演示缺陷", Status: "Resolved"},
			101: {ID: 101, Tracker: "Task", Subject: "已验证任务", Status: "Verified"},
		},
	}

	// 1. 邮件式引用 > / >> 不应被转义
	if got := markupWithContext("> 引用一\n>> 二级引用", ctx); got != "> 引用一\n> > 二级引用" {
		t.Errorf("quote lines got %q", got)
	}
	// 2. 粗斜体组合与混合嵌套列表
	if got := markupWithContext("_*粗斜体*_ 与 *_反序_*", ctx); got != "***粗斜体*** 与 ***反序***" {
		t.Errorf("bold-italic got %q", got)
	}
	if got := markupWithContext("* 一级\n*# 二级有序\n#* 二级无序", ctx); got != "- 一级\n  1. 二级有序\n  - 二级无序" {
		t.Errorf("mixed list got %q", got)
	}
	// 3. <notextile> 与嵌套 <pre><pre><code class="json">
	if got := markupWithContext(`*<notextile>@</notextile>行内代码<notextile>@</notextile>*`, ctx); !strings.Contains(got, "**@行内代码@**") {
		t.Errorf("notextile bold @ got %q", got)
	}
	nestedPre := "<pre><pre><code class=\"json\">\n{\"k\": 1}\n</code></pre></pre>"
	if got := markupWithContext(nestedPre, ctx); !strings.Contains(got, "```json") || !strings.Contains(got, "{\"k\": 1}") || strings.Contains(got, "<pre>") {
		t.Errorf("nested pre code got %q", got)
	}
	// 4. 问题宏与附件链接与图片链接与文档内锚点
	if got := markupWithContext(`#100<code class="issue tracker id"></code>`, ctx); got != "[Bug #100: 演示缺陷](https://example.invalid/redmine/issues/100)" {
		t.Errorf("issue macro tracker+id got %q", got)
	}
	if got := markupWithContext(`#101<code class="issue">自定义文字</code>`, ctx); got != "~~[自定义文字](https://example.invalid/redmine/issues/101)~~" {
		t.Errorf("issue macro custom dimmed got %q", got)
	}
	if got := markupWithContext(`attachment:"file name.zip"`, ctx); got != "[file name.zip](https://example.invalid/redmine/attachments/download/55/file%20name.zip)" {
		t.Errorf("attachment link got %q", got)
	}
	if got := markupWithContext(`!progress.png!:https://example.invalid/`, ctx); got != "[![progress.png](progress.png)](https://example.invalid/)" {
		t.Errorf("image link got %q", got)
	}
	if got := markupWithContext(`[[#检查步骤|跳到步骤]]`, ctx); got != "[跳到步骤](reddesk-anchor:#%E6%A3%80%E6%9F%A5%E6%AD%A5%E9%AA%A4)" {
		t.Errorf("anchor link got %q", got)
	}
	// 5. TOC / collapse 分段解析与 next-td-state 表格宏
	wikiSrc := "h1. 总览\n\n{{>toc}}\n\nh2. 章节\n\n{{collapse(点我展开)\n隐藏内容\n}}\n\n|_. Issue |_. Status |\n|#100<code class=\"issue tracker id next-td-state\"></code>||"
	segs := splitRichSegments(wikiSrc, false, ctx.issueRefs)
	var sawTOC, sawCollapse, sawTable bool
	for _, s := range segs {
		switch s.kind {
		case segTOC:
			sawTOC = true
		case segCollapse:
			sawCollapse = s.collapseTitle == "点我展开" && strings.TrimSpace(s.collapseBody) == "隐藏内容"
		case segTable:
			if len(s.tableRows) == 2 && s.tableRows[1][1].text == "Resolved" {
				sawTable = true
			}
		}
	}
	if !sawTOC || !sawCollapse || !sawTable {
		t.Fatalf("expected TOC/collapse/next-td-state segments: toc=%v collapse=%v table=%v segs=%+v", sawTOC, sawCollapse, sawTable, segs)
	}
	// 6. 表格颜色/背景色/跨列/跨行解析
	tbl := parseRichTableBlockWithRefs([]string{
		`|_. 列1 |_. 列2 |`,
		`|{color:red}. 红字 |={background:green}. 绿底 |`,
		`|\2. 跨两列 |`,
		`|/2. 跨两行 | A |`,
		`| B |`,
	}, false, nil)
	if len(tbl) != 5 || !tbl[1][0].hasColor || !tbl[1][1].hasBg || tbl[2][0].colspan != 2 || !tbl[2][1].covered || tbl[3][0].rowspan != 2 || !tbl[4][0].covTop {
		t.Fatalf("unexpected advanced table matrix: %+v", tbl)
	}
	// 7. 脚注与下划线提取
	if fn := markupWithContext("fn1. 补充说明", ctx); fn != "**[1]** 补充说明" {
		t.Errorf("footnote def got %q", fn)
	}
	if us := extractUnderlineSpans("这是 +下划线文本+ 示例"); len(us) != 1 || us[0] != "下划线文本" {
		t.Errorf("underline spans got %+v", us)
	}
}

func TestOrderedListNumbering(t *testing.T) {
	ctx := richContext{}
	src := "# 列表项 1\n## 子列表项 1\n## 子列表项 2\n# 列表项 2\n## 子列表项 3\n## 子列表项 4"
	want := "1. 列表项 1\n  1. 子列表项 1\n  2. 子列表项 2\n2. 列表项 2\n  1. 子列表项 3\n  2. 子列表项 4"
	if got := markupWithContext(src, ctx); got != want {
		t.Fatalf("nested ordered list:\ngot:\n%s\nwant:\n%s", got, want)
	}
	// 空行中断后重新从 1. 开始
	src2 := "# A\n# B\n\n# C\n# D"
	want2 := "1. A\n2. B\n\n1. C\n2. D"
	if got := markupWithContext(src2, ctx); got != want2 {
		t.Fatalf("broken ordered list:\ngot:\n%s\nwant:\n%s", got, want2)
	}
	// 有序与无序混合：无序重置同级计数，不影响父级计数
	src3 := "# 第一\n#* 无序\n## 子一\n## 子二\n# 第二"
	want3 := "1. 第一\n  - 无序\n  1. 子一\n  2. 子二\n2. 第二"
	if got := markupWithContext(src3, ctx); got != want3 {
		t.Fatalf("mixed ordered/unordered:\ngot:\n%s\nwant:\n%s", got, want3)
	}
}

func TestComputeTableColWidths(t *testing.T) {
	narrow := [][]tableCell{
		{{text: "列1", isHeader: true, colspan: 1}, {text: "列2", isHeader: true, colspan: 1}},
		{{text: "A", colspan: 1}, {text: "B", colspan: 1}},
	}
	widths, total := computeTableColWidths(narrow, 760)
	if len(widths) != 2 || total >= 400 {
		t.Fatalf("expected compact narrow table < 400, got widths=%v total=%v", widths, total)
	}
	wide := [][]tableCell{
		{{text: strings.Repeat("很长的表头内容", 8), isHeader: true, colspan: 1}, {text: strings.Repeat("另一列非常长的内容", 8), isHeader: true, colspan: 1}, {text: strings.Repeat("第三列超长描述", 8), isHeader: true, colspan: 1}},
	}
	wWidths, wTotal := computeTableColWidths(wide, 600)
	if len(wWidths) != 3 || wTotal > 601 {
		t.Fatalf("expected wide table clamped to maxTableW=600, got widths=%v total=%v", wWidths, wTotal)
	}
}

func TestSplitHeadingsMatchesExtractHeadings(t *testing.T) {
	src := "h1. 总览\n\n{{toc}}\n\nh2. 细节\n\n正文一\n\nh2. 细节\n\n正文二"
	headings := extractHeadings(src)
	if len(headings) != 3 || headings[0].index != 0 || headings[1].index != 1 || headings[2].index != 2 {
		t.Fatalf("unexpected headings: %+v", headings)
	}
	segs := splitRichSegmentsFull(src, false, true, nil)
	var gotIdx []int
	for _, s := range segs {
		if s.kind == segHeading {
			gotIdx = append(gotIdx, s.headingIdx)
		}
	}
	if len(gotIdx) != 3 || gotIdx[0] != 0 || gotIdx[1] != 1 || gotIdx[2] != 2 {
		t.Fatalf("expected heading indices [0 1 2], got %v (segs=%+v)", gotIdx, segs)
	}
}

func TestTocMarkerDetection(t *testing.T) {
	for _, marker := range []string{"{{toc}}", "{{>toc}}", "{{<toc}}"} {
		src := "h1. A\n\n" + marker + "\n\nh2. B"
		if !strings.Contains(strings.ToLower(src), "toc}}") {
			t.Fatalf("marker %q should trigger splitHeadings", marker)
		}
		segs := splitRichSegmentsFull(src, false, true, nil)
		var sawTOC, sawHeading bool
		for _, s := range segs {
			if s.kind == segTOC {
				sawTOC = true
			}
			if s.kind == segHeading && s.headingIdx == 1 {
				sawHeading = true
			}
		}
		if !sawTOC || !sawHeading {
			t.Fatalf("marker %q failed: sawTOC=%v sawHeading=%v segs=%+v", marker, sawTOC, sawHeading, segs)
		}
	}
}

func TestParsedRichCacheTracksOnlyReferencedIssues(t *testing.T) {
	m, _, _ := buildConfig(t.Context(), "", "", nil)
	rd := reading{}
	ctx := richContext{issueRefVer: 7, issueRefs: map[int]r.IssueBrief{101: {ID: 101, Subject: "old"}}}
	const src = "参考 ##101"
	c := m.parsedDocument(&rd, "test", src, ctx)
	ctx.issueRefs[102] = r.IssueBrief{ID: 102}
	ctx.issueRefVer++
	if got := m.parsedDocument(&rd, "test", src, ctx); got != c || got.contentVersion != 7 {
		t.Fatal("unrelated issue invalidated document")
	}
	ctx.issueRefs[101] = r.IssueBrief{ID: 101, Subject: "new"}
	ctx.issueRefVer++
	if got := m.parsedDocument(&rd, "test", src, ctx); got.contentVersion != 9 || got.refs[0].Subject != "new" {
		t.Fatal("referenced change not propagated")
	}
}

func TestOverlayAndHistoryCacheKeysComparable(t *testing.T) {
	k1 := overlayLayoutKey{width: 400, height: 120, ctxKey: "a|b|0", rawSrc: "hi"}
	k2 := overlayLayoutKey{width: 400, height: 120, ctxKey: "a|b|0", rawSrc: "hi"}
	k3 := overlayLayoutKey{width: 401, height: 120, ctxKey: "a|b|0", rawSrc: "hi"}
	if k1 != k2 || k1 == k3 {
		t.Fatalf("unexpected overlayLayoutKey equality: %+v %+v %+v", k1, k2, k3)
	}
	h1 := historyCacheKey{issueID: 1, journalCount: 3, updated: "t1", showActivity: false, notes: "", userVer: 2, valid: true}
	h2 := historyCacheKey{issueID: 1, journalCount: 3, updated: "t1", showActivity: false, notes: "", userVer: 2, valid: true}
	h3 := historyCacheKey{issueID: 1, journalCount: 3, updated: "t1", showActivity: true, notes: "", userVer: 2, valid: true}
	if h1 != h2 || h1 == h3 {
		t.Fatalf("unexpected historyCacheKey equality: %+v %+v %+v", h1, h2, h3)
	}
}

func TestIsPlainTableCell(t *testing.T) {
	plain := []string{"", "简单文本", "2026-12-22", "进行中", "3.5 h", "模块 A / 子模块"}
	for _, s := range plain {
		if !isPlainTableCell(s) {
			t.Errorf("expected plain cell for %q", s)
		}
	}
	rich := []string{"#1234", "*粗体*", "https://example.org", "%{color:#ff0000}红字%", "第一行\n第二行", "@user", "-删除-", "[[Wiki]]", "`code`", "!img.png!"}
	for _, s := range rich {
		if isPlainTableCell(s) {
			t.Errorf("expected rich cell for %q", s)
		}
	}
}

func TestSplitLineBranchTokens(t *testing.T) {
	mrs := map[string]gitlab.MergeRequest{
		"feature/demo-8042": {ID: 1, State: "merged", WebURL: "https://gitlab.example.org/mr/1"},
		"hotfix/demo-9001":  {ID: 2, State: "opened", WebURL: "https://gitlab.example.org/mr/2"},
	}

	toks, ok := splitLineBranchTokens("源分支: feature/demo-8042", mrs)
	if !ok || len(toks) != 2 || toks[0].text != "源分支: " || toks[1].branch != "feature/demo-8042" {
		t.Fatalf("unexpected tokens for spaced colon: ok=%v toks=%+v", ok, toks)
	}

	toks, ok = splitLineBranchTokens("源分支:feature/demo-8042 合并后验证", mrs)
	if !ok || len(toks) != 3 || toks[0].text != "源分支:" || toks[1].branch != "feature/demo-8042" || toks[2].text != " 合并后验证" {
		t.Fatalf("unexpected tokens for tight colon: ok=%v toks=%+v", ok, toks)
	}

	toks, ok = splitLineBranchTokens("对比 feature/demo-8042 和 hotfix/demo-9001", mrs)
	if !ok || len(toks) != 4 || toks[1].branch != "feature/demo-8042" || toks[3].branch != "hotfix/demo-9001" {
		t.Fatalf("unexpected tokens for multi-branch line: ok=%v toks=%+v", ok, toks)
	}

	for _, skip := range []string{
		"行内代码 `feature/demo-8042` 忽略",
		"Textile 代码 @feature/demo-8042@ 忽略",
		"含 @ 的代码 @admin1234@feature/demo-8042@ 忽略",
		"链接 https://gitlab.example.org/feature/demo-8042 忽略",
		"前缀 proj:feature/demo-8042 忽略",
	} {
		if got, matched := splitLineBranchTokens(skip, mrs); matched {
			t.Errorf("expected skip for %q, got %+v", skip, got)
		}
	}
}

func TestTextileInlineCodeWithEmbeddedAt(t *testing.T) {
	ctx := richContext{
		baseURL: "https://example.invalid/redmine",
		project: "demo",
		userLogins: map[string]string{
			"alice": "林舟",
			"bob":   "周宁",
		},
	}

	codeCases := []struct {
		in, want string
	}{
		{"密码 @admin1234@example@", "密码 `admin1234@example`"},
		{"登录 @ssh root@10.0.0.1@ 验证", "登录 `ssh root@10.0.0.1` 验证"},
		{"账号 @user@host.local@ 可用", "账号 `user@host.local` 可用"},
		{"表达式 @a@b@c@ 结束", "表达式 `a@b@c` 结束"},
		{"带反引号 @echo `id`@host@", "带反引号 ``echo `id`@host``"},
		{"@foo@ 和 @bar@", "`foo` 和 `bar`"},
	}
	for _, tc := range codeCases {
		got := transformTextileInline(tc.in, ctx)
		if got != tc.want {
			t.Errorf("transformTextileInline(%q) = %q, want %q", tc.in, got, tc.want)
		}
		gotPlain := transformInline(tc.in, ctx)
		if gotPlain != tc.want {
			t.Errorf("transformInline(%q) = %q, want %q", tc.in, gotPlain, tc.want)
		}
	}

	mentionCases := []struct {
		in, want string
	}{
		{"请 @alice 和 @bob 确认", "请 @林舟 和 @周宁 确认"},
		{"请 @alice 通知 @bob 查看 @admin1234@example@", "请 @林舟 通知 @周宁 查看 `admin1234@example`"},
	}
	for _, tc := range mentionCases {
		got := transformTextileInline(tc.in, ctx)
		if got != tc.want {
			t.Errorf("transformTextileInline(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestStaleDocumentDelivery(t *testing.T) {
	m, _, _ := buildConfig(t.Context(), "", "", nil)
	queue := make(chan func(), 1)
	m.updates.post = func(f func()) bool { queue <- f; return true }
	state := &tabViewState{}
	state.read.reset(t.Context())
	doc := &richDocument{}
	m.prepareDocument(state, doc, strings.Repeat("long text\n", 1000), richContext{})
	select {
	case old := <-queue:
		m.prepareDocument(state, doc, "current", richContext{})
		old()
		if doc.Source != "current" {
			t.Fatal("stale worker replaced current text")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("missing worker delivery")
	}
}

func TestUnclosedInlineLinkMakesProgress(t *testing.T) {
	if got := applyTextileStyles("[unfinished *bold*"); got != "[unfinished **bold**" {
		t.Fatal(got)
	}
}

func TestReleaseReadingViewCancelsOwnedState(t *testing.T) {
	m, _, _ := buildConfig(t.Context(), "", "", nil)
	state := &tabViewState{}
	state.read.reset(t.Context())
	ctx := state.read.ctx
	m.editorSyncState("owned").owner = state
	m.editorSyncState("other").owner = &tabViewState{}
	m.releaseTabHeavyState(state)
	if ctx.Err() == nil || m.editorStates["owned"] != nil || m.editorStates["other"] == nil || state.read.docs != nil {
		t.Fatal("reading state or unrelated editor lifecycle broken")
	}
}

func TestWorkerSnapshot(t *testing.T) {
	ctx := richContext{baseURL: "https://example.invalid", issueRefs: map[int]r.IssueBrief{
		1: {ID: 1, Subject: "First"}, 2: {ID: 2, Subject: "Second", Closed: true}, 3: {ID: 3, Subject: "Third"}, 4: {ID: 4, Subject: "Unused"},
	}, userLogins: map[string]string{"tester": "Test User"}}
	src := "##1#note-2 and #2 and #3<code class=\"issue tracker id\"></code> @tester"
	snapshot := ctx.workerSnapshot(src)
	if len(snapshot.issueRefs) != 3 || snapshot.issueRefs[4].ID != 0 {
		t.Fatalf("unexpected references: %v", snapshot.issueRefs)
	}
	want := parseDocumentText(src, ctx)
	clear(ctx.issueRefs)
	clear(ctx.userLogins)
	got := parseDocumentText(src, snapshot)
	if got.source != want.source || snapshot.userLogins["tester"] != "Test User" {
		t.Fatalf("snapshot lost text: %s", got.source)
	}
	plain := snapshot.workerSnapshot("plain")
	if plain.issueRefs != nil || plain.userLogins != nil {
		t.Fatal("plain block retained session maps")
	}
}

func TestPageHeadingAnchors(t *testing.T) {
	tab := &workbench.Tab{Kind: workbench.TabIssue}
	if err := json.Unmarshal([]byte(`{"description":"h2. 问题一：历史作业条目缺失\n\nh3. Foo_bar - API 2.0","journals":[{"notes":"h2. 问题一：历史作业条目缺失"},{"notes":"h1. 问题一：历史作业条目缺失"}]}`), &tab.Issue); err != nil {
		t.Fatal(err)
	}
	state := tabViewState{headingAnchorIndex: map[string]int{}}
	state.indexHeadings(tab)
	for idx, anchor := range []string{"问题一历史作业条目缺失", "Foo_bar-API-20", "问题一历史作业条目缺失-2", "问题一历史作业条目缺失-3"} {
		if got, ok := state.headingAnchorIndex[anchor]; !ok || got != idx {
			t.Fatalf("anchor %q: %+v", anchor, state.headingAnchorIndex)
		}
	}
	state.jumpHeading(3)
	if state.targetNote != 2 || state.highlightHeadingIdx != 3 {
		t.Fatal("comment heading not targeted")
	}
}

func TestTextileMultilineTable(t *testing.T) {
	const row = "|#100<code class=\"issue tracker id next-td-state\"></code>||概要\n补充说明|说明一\n{{collapse(详情)\n内容一\n}}|说明二\n{{collapse(详情)\n内容二\n}}|尾列|A|B|C|D|E|F|G|\n"
	src := "|_. 工单|_. 状态|_. 摘要|_. 记录|_. 附注|_. 结果|_. A|_. B|_. C|_. D|_. E|_. F|_. G|\n" + strings.Repeat(row, 120) + "\nh2. 下一节"
	segs := splitRichSegmentsFull(strings.ReplaceAll(src, "\n", "\r\n"), false, true, map[int]r.IssueBrief{100: {Status: "完成"}})
	if len(segs) != 2 || segs[0].kind != segTable || segs[1].kind != segHeading {
		t.Fatalf("unexpected segmentation: %d", len(segs))
	}
	rows := segs[0].tableRows
	if len(rows) != 121 || len(rows[0]) != 13 {
		t.Fatalf("grid size %dx%d", len(rows), len(rows[0]))
	}
	if widths, total := computeTableColWidths(rows, 680); total > 681 || widths[3] < 68 || widths[4] < 68 {
		t.Fatalf("table wider than viewport: %v", total)
	}
	for i, r := range rows[1:] {
		if r[1].text != "完成" || r[2].text != "概要\n补充说明" || r[5].text != "尾列" {
			t.Fatalf("misaligned row %d: %+v", i, r)
		}
		for _, c := range r[3:5] {
			parts := splitRichSegments(c.text, false)
			if len(parts) != 2 || parts[1].kind != segCollapse {
				t.Fatalf("missing collapse: %+v", parts)
			}
		}
	}
	for _, boundary := range []string{"", "h2. 下一节", "|新行|", "<pre>", "~~~"} {
		rows, end := readTableRows([]string{"|表头|", "|残缺", boundary, "正文|"}, 0)
		if end != 1 || len(rows) != 1 {
			t.Fatalf("swallowed %q", boundary)
		}
	}
}

func TestVisibleTextileComments(t *testing.T) {
	const marker = "<!-- metadata -->"
	for _, tc := range []struct{ src, want string }{
		{"|<!-- project-note:sample:1 -->正文<!-- /project-note:sample:1 -->|", "|正文|"},
		{"前<!-- 隐藏\n内容 -->后", "前后"},
		{"\\<!-- summary-managed:sample -->", ""},
		{"未结束<!-- 保留", "未结束<!-- 保留"},
		{"<pre>" + marker + "</pre>" + marker, "<pre>" + marker + "</pre>"},
		{"<notextile>" + marker + "</notextile>", "<notextile>" + marker + "</notextile>"},
		{"@" + marker + "@", "@" + marker + "@"},
		{"```html\n" + marker + "\n```", "```html\n" + marker + "\n```"},
	} {
		if got := visibleTextile(tc.src); got != tc.want {
			t.Errorf("%q => %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestTextileListBold(t *testing.T) {
	for _, tc := range []struct {
		src, text, bold string
	}{
		{"* *重点*：说明", "重点：说明", "重点"},
		{"# *注意：*说明", "注意：说明", "注意："},
		{"*# 状态：*完成*（已验证）", "状态：完成（已验证）", "完成"},
		{"#* 请*立即*处理", "请立即处理", "立即"},
		{"** *甲* *乙*、*丙*", "甲 乙、丙", "甲乙丙"},
		{"* *执行 @a*b@ 命令* 后", "执行 a*b 命令 后", "执行 a*b 命令"},
		{"* @*代码*@ 和 <notextile>*原文*</notextile>", "*代码* 和 *原文*", ""},
		{"# 2*3*4 和 **Markdown**", "2*3*4 和 **Markdown**", ""},
	} {
		var doc markdown.Document
		doc.Parse(parseDocumentText(tc.src, richContext{}).source)
		if len(doc.Blocks) != 1 || doc.Blocks[0].Kind != markdown.Item {
			t.Errorf("%q: expected one list item, got %+v", tc.src, doc.Blocks)
			continue
		}
		var text, bold strings.Builder
		for _, span := range doc.Spans(&doc.Blocks[0]) {
			text.WriteString(span.Text)
			if span.Style&markdown.Bold != 0 {
				bold.WriteString(span.Text)
			}
		}
		if text.String() != tc.text || bold.String() != tc.bold {
			t.Errorf("%q: text=%q bold=%q, want %q and %q", tc.src, text.String(), bold.String(), tc.text, tc.bold)
		}
	}
}
