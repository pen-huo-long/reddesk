package ui

import (
	"testing"

	"github.com/vivaui/viva/markdown"

	r "reddesk/internal/redmine"
)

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
