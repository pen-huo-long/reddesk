package ui

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/markdown"

	r "reddesk/internal/redmine"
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
