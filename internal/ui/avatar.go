package ui

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
)

func userInitials(name string) string {
	s := strings.TrimSpace(name)
	if s == "" {
		return "?"
	}
	// 优先提取最后一段连续中文字符的首字（如 "TEAM-A 张明" -> "张"，"林舟" -> "林"）
	var lastRunes []rune
	var cur []rune
	for _, ch := range s {
		if unicode.Is(unicode.Han, ch) {
			cur = append(cur, ch)
		} else if len(cur) > 0 {
			lastRunes = cur
			cur = nil
		}
	}
	if len(cur) > 0 {
		lastRunes = cur
	}
	if len(lastRunes) > 0 {
		return string(lastRunes[0])
	}
	r, _ := utf8.DecodeRuneInString(s)
	if r <= unicode.MaxASCII && unicode.IsLetter(r) {
		return string(unicode.ToUpper(r))
	}
	for _, ch := range s {
		if unicode.IsLetter(ch) {
			return string(unicode.ToUpper(ch))
		}
	}
	return string(r)
}

func cropCircleBitmap(src gfx.Bitmap) (gfx.Bitmap, bool) {
	w, h := src.Width, src.Height
	side := min(w, h)
	if side <= 0 || len(src.Pix) < w*h*4 {
		return gfx.Bitmap{}, false
	}
	ox := (w - side) / 2
	oy := (h - side) / 2
	stride := src.Stride
	if stride <= 0 {
		stride = w * 4
	}
	dstPix := make([]byte, side*side*4)
	r := float64(side) / 2
	for y := range side {
		for x := range side {
			dx := float64(x) + 0.5 - r
			dy := float64(y) + 0.5 - r
			dist := math.Hypot(dx, dy)
			if dist > r+0.5 {
				continue
			}
			si := (oy+y)*stride + (ox+x)*4
			di := (y*side + x) * 4
			b, g, red, a := src.Pix[si], src.Pix[si+1], src.Pix[si+2], src.Pix[si+3]
			if dist > r-0.5 {
				fade := math.Max(0, math.Min(1, r+0.5-dist))
				a = uint8(float64(a) * fade)
			}
			dstPix[di], dstPix[di+1], dstPix[di+2], dstPix[di+3] = b, g, red, a
		}
	}
	return gfx.Bitmap{
		Width:  side,
		Height: side,
		Stride: side * 4,
		Pix:    dstPix,
	}, true
}

func (m *model) currentAvatarBitmap() (gfx.Bitmap, bool) {
	if len(m.UserAvatar) == 0 || m.UserAvatarVer == 0 {
		return gfx.Bitmap{}, false
	}
	if m.avatarVer != m.UserAvatarVer {
		m.avatarVer = m.UserAvatarVer
		m.avatarBitmap = gfx.Bitmap{}
		if bm, err := decodePicture(m.UserAvatar); err == nil && bm.Width > 0 && bm.Height > 0 {
			if circled, ok := cropCircleBitmap(bm); ok {
				m.localBitmapSeq++
				circled.ID = (1 << 60) | m.localBitmapSeq
				circled.Version = 1
				m.avatarBitmap = circled
			}
		}
	}
	return m.avatarBitmap, m.avatarBitmap.Width > 0
}
