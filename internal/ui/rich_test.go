package ui

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/markdown"

	r "reddesk/internal/redmine"
)

func TestTextileTableAndLinks(t *testing.T) {
	ctx := richContext{baseURL: "https://example.invalid/redmine", project: "demo"}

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

	// 2. 不破坏原有 GFM 表格与代码块
	gfm := "| A | B |\n| --- | :---: |\n| 1 | 2 |"
	gfmOut := markupWithContext(gfm, ctx)
	if !strings.Contains(gfmOut, "| --- | :---: |") {
		t.Fatalf("GFM separator corrupted: %s", gfmOut)
	}
	fenced := "```\n|_. a |_. b |\n#8042 [[Home]]\n```"
	fencedOut := markupWithContext(fenced, ctx)
	if fencedOut != fenced {
		t.Fatalf("fenced code block modified:\ngot:  %s\nwant: %s", fencedOut, fenced)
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
	if out := markupWithContext("[[NoProj]]", richContext{baseURL: ctx.baseURL}); out != "[[NoProj]]" {
		t.Errorf("wiki link without project should stay raw, got %s", out)
	}

	// 4. 工单号引用与保护规则（含 ## 双井号快链及 Textile 扩展样式）
	issueCases := []struct {
		src, want string
	}{
		{"详见 #8042。", "详见 [#8042](https://example.invalid/redmine/issues/8042)。"},
		{"详见 ##167209。", "详见 [##167209](https://example.invalid/redmine/issues/167209)。"},
		{"#8031 与 ##8042", "[#8031](https://example.invalid/redmine/issues/8031) 与 [##8042](https://example.invalid/redmine/issues/8042)"},
		{"### 标题123 不转换", "### 标题123 不转换"},
		{"###123 不转换", "###123 不转换"},
		{"代码 `#8042` 和 `##167209` 不转换", "代码 `#8042` 和 `##167209` 不转换"},
		{"路径 /issues/#8042 不转换", "路径 /issues/#8042 不转换"},
		{"已有 [链接](https://other.invalid/#8042) 不转换", "已有 [链接](https://other.invalid/#8042) 不转换"},
		{"裸链接 https://other.invalid/page#8042 不转换", "裸链接 https://other.invalid/page#8042 不转换"},
		{"实体 &#123; 不转换", "实体 &#123; 不转换"},
		{"%{color:red}填写说明：%", "填写说明："},
		{"请保留 _斜体_ 与 foo_bar", "请保留 *斜体* 与 foo_bar"},
		{"旧版 -废弃项- 与 2026-12-03", "旧版 ~~废弃项~~ 与 2026-12-03"},
		{"高亮 +重点+ 与 C++", "高亮 重点 与 C++"},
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
		"![截图](Progress.png)":                                                 18,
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
}
