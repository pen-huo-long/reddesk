package ui

import (
	"math"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
)

// Surfaces follow declaration order, including non-Markdown content such as
// branch buttons and plain table cells. Only the current frame is retained.
type richSurface struct {
	doc       *richDocument
	text, sep string
	bounds    gfx.Rect
}

type richSelection struct {
	v.TextSelection
	parts []richSurface
	next  []richSurface
}

func (s *richSelection) add(doc *richDocument, text, sep string) int {
	i := len(s.next)
	s.next = append(s.next, richSurface{doc: doc, text: text, sep: sep})
	return i
}

func (s *richSelection) finishFrame() {
	// Never transfer an existing selection to different content after folding,
	// changing a filter or evicting an offscreen history group.
	if len(s.next) != len(s.parts) && !s.Dragging() && s.Empty() {
		s.Clear()
	} else if s.Dragging() || !s.Empty() {
		last := max(s.Anchor.Surface, s.Focus.Surface)
		if last >= len(s.next) || last >= len(s.parts) {
			s.Clear()
		} else {
			for i, p := range s.next[:last+1] {
				if old := s.parts[i]; old.doc != p.doc || old.text != p.text {
					s.Clear()
					break
				}
			}
		}
	}
	clear(s.parts)
	s.parts, s.next = s.next, s.parts[:0]
	s.syncRanges()
}

func (s *richSelection) syncRanges() {
	for i, p := range s.parts {
		if p.doc != nil {
			p.doc.Selection = s.In(i)
		}
	}
}

func (s *richSelection) textOf(i int) string {
	p := s.parts[i]
	if p.doc != nil {
		return p.doc.PlainText()
	}
	return p.text
}

func (s *richSelection) at(pt gfx.Point) (v.TextPoint, bool) {
	best := float32(math.MaxFloat32)
	var point v.TextPoint
	for i, p := range s.parts {
		b := p.bounds
		if b.Width <= 0 || b.Height <= 0 {
			continue
		}
		dx := max(b.X-pt.X, pt.X-b.X-b.Width, 0)
		dy := max(b.Y-pt.Y, pt.Y-b.Y-b.Height, 0)
		dist := dx*dx + dy*dy
		if dist >= best {
			continue
		}
		off := 0
		if p.doc != nil {
			var ok bool
			off, ok = p.doc.OffsetAt(pt)
			if !ok {
				continue
			}
		} else if pt.Y >= b.Y+b.Height || pt.Y >= b.Y && pt.X >= b.X+b.Width/2 {
			off = len(p.text)
		}
		best, point = dist, v.TextPoint{Surface: i, Offset: off}
		if dist == 0 {
			break
		}
	}
	return point, best < math.MaxFloat32
}

func (s *richSelection) pointer(event gfx.PointerEvent) v.TextSelectionResult {
	result := s.PointerWithText(event, s.at, s.textOf)
	if result.Changed {
		s.syncRanges()
	}
	return result
}

func (s *richSelection) copyText() string {
	var out strings.Builder
	for i, p := range s.parts {
		part := s.In(i)
		if part.Anchor == part.Focus {
			continue
		}
		var text string
		if p.doc != nil {
			text = p.doc.SelectedText()
		} else {
			a, b := part.Range([]byte(p.text))
			text = p.text[a:b]
		}
		if text == "" || text == "\u200b" {
			continue
		}
		if out.Len() > 0 {
			out.WriteString(p.sep)
		}
		out.WriteString(text)
	}
	return out.String()
}

func (s *richSelection) selectDoc(doc *richDocument) {
	for i, p := range s.parts {
		if p.doc == doc {
			s.Select(v.TextPoint{Surface: i}, v.TextPoint{Surface: i, Offset: doc.TextLen()})
			s.syncRanges()
			return
		}
	}
}

// Keep buttons interactive. During a drag from rich text a crossed control
// contributes its original text, never its status, tooltip or action labels.
func (s *richSelection) include(box v.Box, text, sep string) {
	i := s.add(nil, text, sep)
	box.DrawOver(func(d *v.DrawContext) {
		if i >= len(s.parts) {
			return
		}
		s.parts[i].bounds = d.Rect
		part := s.In(i)
		if part.Anchor != part.Focus && min(part.Anchor, part.Focus) < len(text) {
			d.Canvas.Fill(d.Rect, gfx.RGBA(65, 135, 240, 65))
		}
	})
}
