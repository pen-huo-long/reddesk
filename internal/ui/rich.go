package ui

import (
	"context"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	md "github.com/vivaui/viva/ui/markdown"
	r "reddesk/internal/redmine"
)

var (
	heading        = regexp.MustCompile(`^h([1-6])\. +`)
	textileImage   = regexp.MustCompile(`(?i)!(?:[<>=]|\{[^{}!]*\}|\([^()!]*\)|\s)*((?:[^!\n]+\.(?:png|jpe?g|gif|mp4|mov|webm|mkv|avi|m4v)|[^!\s]*/attachments/(?:download/|thumbnail/)?[0-9]+)(?:\?[^!\s]*)?)(?:\([^!]*\))?\s*!`)
	attachmentPath = regexp.MustCompile(`(?:^|/)attachments/(?:download/|thumbnail/)?([0-9]+)(?:/[^/]*)?$`)
	textileCode    = regexp.MustCompile(`@([^@\n]+)@`)
	textileBold    = regexp.MustCompile(`(^|[[:space:]])\*([^*\n]+)\*([[:space:]]|$)`)
	textileLink    = regexp.MustCompile(`"([^"]+)":(https?://[^[:space:]]+)`)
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
			dest := strings.ReplaceAll(name, " ", "%20")
			if !strings.Contains(name, "/") {
				dest = strings.NewReplacer("#", "%23", "(", "%28", ")", "%29").Replace(dest)
			}
			return "![" + name + "](" + dest + ")"
		})
		line = textileLink.ReplaceAllString(line, "[$1]($2)")
		line = textileCode.ReplaceAllString(line, "`$1`")
		lines[i] = textileBold.ReplaceAllString(line, "$1**$2**$3")
	}
	return strings.Join(lines, "\n")
}

type richDocument struct {
	md.State
	images map[int]bool
}

type reading struct {
	ctx      context.Context
	docs     map[string]*richDocument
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
		doc = &richDocument{State: md.State{Source: markup(src), Style: md.Style{Size: 15, LineHeight: 23}}, images: make(map[int]bool)}
		doc.Style.Image = func(dest string) (gfx.Bitmap, bool) {
			if a, ok := inlineImage(dest, m.Base, attachments); ok {
				doc.images[a.ID] = true
				p := m.previewFor(a)
				return p.bitmap, p.bitmap.Width > 0
			}
			return gfx.Bitmap{}, false
		}
		m.read.docs[id] = doc
	}
	h := max(float32(24), doc.Height())
	imageCount := len(doc.images)
	md.View("富文本 "+id, &doc.State).FillWidth().Height(h).Shrink(0).DrawOver(func(d *v.DrawContext) {
		if max(float32(24), doc.Height()) != h || imageCount != len(doc.images) {
			d.Frame.RequestRelayout()
		}
	})
	if id != "Wiki" {
		for _, a := range attachments {
			if doc.images[a.ID] {
				p := m.read.previews[a.ID]
				if p != nil && !p.busy && p.bitmap.Width == 0 {
					body(a.Filename)
					m.media(a)
				}
			}
			if a.Kind() == "video" && a.Filename != "" && (strings.Contains(src, a.Filename) || strings.Contains(src, url.PathEscape(a.Filename))) {
				body(a.Filename)
				m.media(a)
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
		if id == a.ID || (id == 0 && strings.EqualFold(name, a.Filename)) {
			return a, true
		}
	}
	return r.Attachment{}, false
}
