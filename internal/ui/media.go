package ui

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
)

const (
	maxMediaCacheBytes int64 = 64 << 20
	maxPreviewWidth          = 2048
	maxPreviewHeight         = 4096
	maxPreviewPixels         = 4_000_000
)

type mediaCacheEntry struct {
	bitmap gfx.Bitmap
	bytes  int64
}

type mediaBitmapCache struct {
	maxBytes int64
	bytes    int64
	entries  map[int]*mediaCacheEntry
	order    []int
}

func newMediaBitmapCache(maxBytes int64) *mediaBitmapCache {
	if maxBytes <= 0 {
		maxBytes = maxMediaCacheBytes
	}
	return &mediaBitmapCache{
		maxBytes: maxBytes,
		entries:  make(map[int]*mediaCacheEntry),
	}
}

func (c *mediaBitmapCache) moveToBack(id int) {
	n := len(c.order)
	if n > 0 && c.order[n-1] == id {
		return
	}
	for i := range c.order {
		if c.order[i] == id {
			copy(c.order[i:], c.order[i+1:])
			c.order[n-1] = id
			return
		}
	}
	c.order = append(c.order, id)
}

func (c *mediaBitmapCache) Get(id int) (gfx.Bitmap, bool) {
	if c == nil || id <= 0 {
		return gfx.Bitmap{}, false
	}
	e, ok := c.entries[id]
	if !ok {
		return gfx.Bitmap{}, false
	}
	c.moveToBack(id)
	return e.bitmap, e.bitmap.Width > 0
}

func (c *mediaBitmapCache) Put(id int, bm gfx.Bitmap) {
	if c == nil || id <= 0 || bm.Width <= 0 || bm.Height <= 0 {
		return
	}
	size := int64(len(bm.Pix))
	if old, ok := c.entries[id]; ok {
		c.bytes -= old.bytes
		old.bitmap = bm
		old.bytes = size
		c.bytes += size
		c.moveToBack(id)
	} else {
		c.entries[id] = &mediaCacheEntry{bitmap: bm, bytes: size}
		c.bytes += size
		c.order = append(c.order, id)
	}
	for c.bytes > c.maxBytes && len(c.order) > 1 {
		evictID := c.order[0]
		c.order = c.order[1:]
		if e, ok := c.entries[evictID]; ok {
			c.bytes -= e.bytes
			delete(c.entries, evictID)
		}
	}
}

func (c *mediaBitmapCache) Clear() {
	if c == nil {
		return
	}
	clear(c.entries)
	c.order = c.order[:0]
	c.bytes = 0
}

func (c *mediaBitmapCache) Bytes() int64 {
	if c == nil {
		return 0
	}
	return c.bytes
}

func (c *mediaBitmapCache) Len() int {
	if c == nil {
		return 0
	}
	return len(c.entries)
}

type preview struct {
	video      []byte
	busy       bool
	loadedOnce bool
	reloadGen  uint64
	message    string
}

func decodePicture(data []byte) (gfx.Bitmap, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16384 || cfg.Height > 16384 || cfg.Width*cfg.Height > 16000000 {
		return gfx.Bitmap{}, errors.New("图片格式无效或尺寸过大")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return gfx.Bitmap{}, errors.New("图片解码失败")
	}
	scale := max(1.0, float64(cfg.Width)/float64(maxPreviewWidth), float64(cfg.Height)/float64(maxPreviewHeight))
	w, h := max(1, int(math.Round(float64(cfg.Width)/scale))), max(1, int(math.Round(float64(cfg.Height)/scale)))
	if w*h > maxPreviewPixels {
		ps := math.Sqrt(float64(w*h) / float64(maxPreviewPixels))
		w = max(1, int(float64(w)/ps))
		h = max(1, int(float64(h)/ps))
	}
	b := gfx.Bitmap{Width: w, Height: h, Stride: w * 4, Pix: make([]byte, w*h*4)}
	bounds := img.Bounds()
	minX, minY := bounds.Min.X, bounds.Min.Y
	if w == cfg.Width && h == cfg.Height {
		copyBitmap1to1(&b, img, minX, minY, w, h)
		return b, nil
	}
	downsampleBoxFilter(&b, img, minX, minY, cfg.Width, cfg.Height, w, h)
	return b, nil
}

func copyBitmap1to1(b *gfx.Bitmap, img image.Image, minX, minY, w, h int) {
	switch src := img.(type) {
	case *image.RGBA:
		for y := range h {
			rowOff := (minY + y - src.Rect.Min.Y) * src.Stride
			colOff := (minX - src.Rect.Min.X) * 4
			dstOff := y * w * 4
			for x := range w {
				si := rowOff + colOff + x*4
				di := dstOff + x*4
				b.Pix[di] = src.Pix[si+2]
				b.Pix[di+1] = src.Pix[si+1]
				b.Pix[di+2] = src.Pix[si]
				b.Pix[di+3] = src.Pix[si+3]
			}
		}
	case *image.NRGBA:
		for y := range h {
			rowOff := (minY + y - src.Rect.Min.Y) * src.Stride
			colOff := (minX - src.Rect.Min.X) * 4
			dstOff := y * w * 4
			for x := range w {
				si := rowOff + colOff + x*4
				di := dstOff + x*4
				a := uint32(src.Pix[si+3])
				if a == 255 {
					b.Pix[di] = src.Pix[si+2]
					b.Pix[di+1] = src.Pix[si+1]
					b.Pix[di+2] = src.Pix[si]
					b.Pix[di+3] = 255
				} else if a == 0 {
					b.Pix[di], b.Pix[di+1], b.Pix[di+2], b.Pix[di+3] = 0, 0, 0, 0
				} else {
					rr := ((uint32(src.Pix[si]) * 0x101 * a) / 0xff) >> 8
					gg := ((uint32(src.Pix[si+1]) * 0x101 * a) / 0xff) >> 8
					bb := ((uint32(src.Pix[si+2]) * 0x101 * a) / 0xff) >> 8
					b.Pix[di] = byte(bb)
					b.Pix[di+1] = byte(gg)
					b.Pix[di+2] = byte(rr)
					b.Pix[di+3] = byte(a)
				}
			}
		}
	case *image.YCbCr:
		for y := range h {
			sy := minY + y
			dstOff := y * w * 4
			for x := range w {
				sx := minX + x
				yi := src.YOffset(sx, sy)
				ci := src.COffset(sx, sy)
				rr, gg, bb := color.YCbCrToRGB(src.Y[yi], src.Cb[ci], src.Cr[ci])
				di := dstOff + x*4
				b.Pix[di] = bb
				b.Pix[di+1] = gg
				b.Pix[di+2] = rr
				b.Pix[di+3] = 255
			}
		}
	default:
		for y := range h {
			sy := minY + y
			dstOff := y * w * 4
			for x := range w {
				red, g, blue, alpha := img.At(minX+x, sy).RGBA()
				di := dstOff + x*4
				b.Pix[di], b.Pix[di+1], b.Pix[di+2], b.Pix[di+3] = byte(blue>>8), byte(g>>8), byte(red>>8), byte(alpha>>8)
			}
		}
	}
}

// downsampleBoxFilter 使用区域平均缩小图像，输出预乘 Alpha 的 BGRA 像素，
// 避免最近邻采样跳像素导致截图文字锯齿与线条失真。
func downsampleBoxFilter(b *gfx.Bitmap, img image.Image, minX, minY, srcW, srcH, dstW, dstH int) {
	scaleX := float64(srcW) / float64(dstW)
	scaleY := float64(srcH) / float64(dstH)
	rgbaSrc, isRGBA := img.(*image.RGBA)
	nrgbaSrc, isNRGBA := img.(*image.NRGBA)
	ycbcrSrc, isYCbCr := img.(*image.YCbCr)

	for dy := range dstH {
		sy0 := float64(dy) * scaleY
		sy1 := min(float64(dy+1)*scaleY, float64(srcH))
		iy0 := max(0, int(math.Floor(sy0)))
		iy1 := min(srcH, int(math.Ceil(sy1)))
		dstOff := dy * dstW * 4
		for dx := range dstW {
			sx0 := float64(dx) * scaleX
			sx1 := min(float64(dx+1)*scaleX, float64(srcW))
			ix0 := max(0, int(math.Floor(sx0)))
			ix1 := min(srcW, int(math.Ceil(sx1)))

			var sumR, sumG, sumB, sumA, sumW float64
			for iy := iy0; iy < iy1; iy++ {
				wy := min(float64(iy+1), sy1) - max(float64(iy), sy0)
				if wy <= 0 {
					continue
				}
				sy := minY + iy
				for ix := ix0; ix < ix1; ix++ {
					wx := min(float64(ix+1), sx1) - max(float64(ix), sx0)
					if wx <= 0 {
						continue
					}
					w := wx * wy
					sx := minX + ix
					var rr, gg, bb, aa float64
					switch {
					case isRGBA:
						si := (sy-rgbaSrc.Rect.Min.Y)*rgbaSrc.Stride + (sx-rgbaSrc.Rect.Min.X)*4
						rr = float64(rgbaSrc.Pix[si])
						gg = float64(rgbaSrc.Pix[si+1])
						bb = float64(rgbaSrc.Pix[si+2])
						aa = float64(rgbaSrc.Pix[si+3])
					case isNRGBA:
						si := (sy-nrgbaSrc.Rect.Min.Y)*nrgbaSrc.Stride + (sx-nrgbaSrc.Rect.Min.X)*4
						aa = float64(nrgbaSrc.Pix[si+3])
						af := aa / 255.0
						rr = float64(nrgbaSrc.Pix[si]) * af
						gg = float64(nrgbaSrc.Pix[si+1]) * af
						bb = float64(nrgbaSrc.Pix[si+2]) * af
					case isYCbCr:
						yi := ycbcrSrc.YOffset(sx, sy)
						ci := ycbcrSrc.COffset(sx, sy)
						r8, g8, b8 := color.YCbCrToRGB(ycbcrSrc.Y[yi], ycbcrSrc.Cb[ci], ycbcrSrc.Cr[ci])
						rr, gg, bb, aa = float64(r8), float64(g8), float64(b8), 255
					default:
						r16, g16, b16, a16 := img.At(sx, sy).RGBA()
						rr = float64(r16) / 257.0
						gg = float64(g16) / 257.0
						bb = float64(b16) / 257.0
						aa = float64(a16) / 257.0
					}
					sumR += rr * w
					sumG += gg * w
					sumB += bb * w
					sumA += aa * w
					sumW += w
				}
			}
			di := dstOff + dx*4
			if sumW <= 0 {
				continue
			}
			b.Pix[di] = byte(min(max(math.Round(sumB/sumW), 0), 255))
			b.Pix[di+1] = byte(min(max(math.Round(sumG/sumW), 0), 255))
			b.Pix[di+2] = byte(min(max(math.Round(sumR/sumW), 0), 255))
			b.Pix[di+3] = byte(min(max(math.Round(sumA/sumW), 0), 255))
		}
	}
}

func (m *model) cachedMediaBitmap(id int) (gfx.Bitmap, bool) {
	if m.mediaCache == nil {
		return gfx.Bitmap{}, false
	}
	return m.mediaCache.Get(id)
}

func (m *model) previewFor(state *tabViewState, a r.Attachment) *preview {
	if state.read.previews == nil {
		state.read.previews = make(map[int]*preview)
	}
	if p := state.read.previews[a.ID]; p != nil {
		if a.Kind() == "image" && !p.busy && p.message == "" && p.loadedOnce && p.reloadGen != state.enterGen {
			if _, ok := m.cachedMediaBitmap(a.ID); !ok {
				p.reloadGen = state.enterGen
				m.loadMedia(state, a, p, false)
			}
		}
		return p
	}
	p := &preview{reloadGen: state.enterGen}
	state.read.previews[a.ID] = p
	if _, ok := m.cachedMediaBitmap(a.ID); ok {
		p.loadedOnce = true
		return p
	}
	if a.Kind() == "image" && len(state.read.previews) <= 24 {
		m.loadMedia(state, a, p, false)
	}
	return p
}

func (m *model) loadMedia(state *tabViewState, a r.Attachment, p *preview, play bool) {
	ctx, client, post, slots := state.read.ctx, m.MediaClient(), m.updates.post, state.read.slots
	if ctx == nil || client == nil || p.busy {
		return
	}
	if a.Kind() == "video" {
		if old := state.read.previews[state.read.videoID]; old != nil && old != p {
			old.video = nil
		}
		state.read.videoID = a.ID
	}
	p.busy = true
	cached := p.video
	go func() {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		defer func() { <-slots }()
		var err error
		data := cached
		if data == nil {
			data, err = client.Media(ctx, a)
		}
		var b gfx.Bitmap
		if err == nil {
			img := data
			if a.Kind() == "video" {
				img, err = video(ctx, a.Filename, data, play)
				if err != nil {
					err = errors.New("视频处理失败，请检查格式及 FFmpeg 安装")
				}
			}
			if err == nil && !play {
				b, err = decodePicture(img)
			}
		}
		post(func() {
			if ctx.Err() != nil {
				return
			}
			p.busy = false
			if errors.Is(err, r.Status(401)) {
				m.Logout(err.Error())
				return
			}
			if err != nil {
				p.message = err.Error()
				return
			}
			p.message = ""
			if a.Kind() == "video" && state.read.videoID == a.ID {
				p.video = data
			}
			if !play {
				if b.Width > 0 && a.ID > 0 {
					b.ID = uint64(a.ID)
					b.Version = 1
					if m.mediaCache == nil {
						m.mediaCache = newMediaBitmapCache(maxMediaCacheBytes)
					}
					m.mediaCache.Put(a.ID, b)
					p.loadedOnce = true
				}
				for _, d := range state.read.docs {
					d.overlayValid = false
					d.Relayout()
				}
				if state.pinNote && state.targetNote > 0 {
					state.jumpToNote = 5
				}
				if state.pinHeading && state.jumpToHeadingIdx >= 0 {
					state.jumpToHeadingFrames = 5
				}
			}
		})
	}()
}

func (m *model) media(state *tabViewState, a r.Attachment) {
	if a.Kind() == "" || a.ID <= 0 {
		return
	}
	p := m.previewFor(state, a)
	b, hasBitmap := m.cachedMediaBitmap(a.ID)
	if hasBitmap {
		maxW := float32(760)
		if state != nil && state.contentWidth > 0 {
			maxW = min(max(state.contentWidth-48, 520), 960)
		}
		const maxH float32 = 720
		scale := max(1, float32(b.Width)/maxW, float32(b.Height)/maxH)
		v.Image(b).Size(float32(b.Width)/scale, float32(b.Height)/scale).Shrink(0)
	}
	if p.busy {
		components.Small("正在读取或播放媒体…")
		return
	}
	if p.message != "" {
		components.Small(p.message)
	}
	if !hasBitmap {
		if components.Secondary("加载预览") {
			m.loadMedia(state, a, p, false)
		}
	} else if a.Kind() == "video" && components.Secondary("播放视频") {
		m.loadMedia(state, a, p, true)
	}
}
