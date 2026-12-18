package ui

import (
	"context"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	md "github.com/vivaui/viva/ui/markdown"
	r "reddesk/internal/redmine"
)

var (
	heading      = regexp.MustCompile(`^h([1-6])\. +`)
	textileImage = regexp.MustCompile(`(?i)!([^!\n]+\.(?:png|jpe?g|gif|mp4|mov|webm|mkv|avi|m4v))(?:\([^!]*\))?!`)
	textileCode  = regexp.MustCompile(`@([^@\n]+)@`)
	textileBold  = regexp.MustCompile(`(^|[[:space:]])\*([^*\n]+)\*([[:space:]]|$)`)
	textileLink  = regexp.MustCompile(`"([^"]+)":(https?://[^[:space:]]+)`)
)

// Translate common Redmine Textile blocks without touching fenced examples.
func markup(src string) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	fence := ""
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if fence != "" {
			if t == fence {
				if fence == "</pre>" {
					lines[i] = "```"
				}
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:3]
			continue
		}
		if t == "<pre>" {
			lines[i] = "```"
			fence = "</pre>"
			continue
		}
		if strings.HasPrefix(t, "<pre>") && strings.HasSuffix(t, "</pre>") {
			lines[i] = "```\n" + t[5:len(t)-6] + "\n```"
			continue
		}
		if h := heading.FindStringSubmatch(line); h != nil {
			line = strings.Repeat("#", int(h[1][0]-'0')) + " " + line[len(h[0]):]
		}
		if strings.HasPrefix(line, "bq. ") {
			line = "> " + line[4:]
		}
		if strings.HasPrefix(line, "# ") && ((i > 0 && strings.HasPrefix(lines[i-1], "1. ")) || (i+1 < len(lines) && strings.HasPrefix(lines[i+1], "# "))) {
			line = "1. " + line[2:]
		}
		line = textileImage.ReplaceAllStringFunc(line, func(ref string) string {
			name := textileImage.FindStringSubmatch(ref)[1]
			return "![" + name + "](" + strings.ReplaceAll(name, " ", "%20") + ")"
		})
		line = textileLink.ReplaceAllString(line, "[$1]($2)")
		line = textileCode.ReplaceAllString(line, "`$1`")
		lines[i] = textileBold.ReplaceAllString(line, "$1**$2**$3")
	}
	return strings.Join(lines, "\n")
}

type reading struct {
	ctx      context.Context
	docs     map[string]*md.State
	previews map[int]*preview
	slots    chan struct{}
	videoID  int
}

func (m *model) rich(id, src string, attachments []r.Attachment) {
	if m.raw || src == "" {
		body(src)
		return
	}
	doc := m.read.docs[id]
	if doc == nil {
		doc = &md.State{Source: markup(src), Style: md.Style{Size: 15, LineHeight: 23}}
		doc.Style.Image = func(dest string) (gfx.Bitmap, bool) {
			u, err := url.Parse(dest)
			if err == nil && (u.Host == "" || (m.MediaClient() != nil && u.Scheme+"://"+u.Host == origin(m.MediaClient().Base()))) {
				for i := len(attachments) - 1; i >= 0; i-- {
					a := attachments[i]
					if a.Filename == path.Base(u.Path) && a.ID > 0 && a.Kind() == "image" {
						p := m.previewFor(a)
						return p.bitmap, p.bitmap.Width > 0
					}
				}
			}
			return gfx.Bitmap{}, false
		}
		m.read.docs[id] = doc
	}
	h := max(float32(24), doc.Height())
	md.View("富文本 "+id, doc).FillWidth().Height(h).Shrink(0).DrawOver(func(d *v.DrawContext) {
		if max(float32(24), doc.Height()) != h {
			d.Frame.RequestRelayout()
		}
	})
	if id != "Wiki" {
		for _, a := range attachments {
			if a.Kind() == "video" && a.Filename != "" && (strings.Contains(src, a.Filename) || strings.Contains(src, url.PathEscape(a.Filename))) {
				body(a.Filename)
				m.media(a)
			}
		}
	}
}

func origin(base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
