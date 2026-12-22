package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	"golang.org/x/sys/unix"
	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
)

const (
	maxMediaCacheBytes int64 = 64 << 20
	maxPreviewWidth          = 960
	maxPreviewHeight         = 720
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
	scale := max(1, float64(cfg.Width)/float64(maxPreviewWidth), float64(cfg.Height)/float64(maxPreviewHeight))
	w, h := max(1, int(float64(cfg.Width)/scale)), max(1, int(float64(cfg.Height)/scale))
	b := gfx.Bitmap{Width: w, Height: h, Stride: w * 4, Pix: make([]byte, w*h*4)}
	bounds := img.Bounds()
	minX, minY := bounds.Min.X, bounds.Min.Y
	switch src := img.(type) {
	case *image.RGBA:
		for y := range h {
			sy := minY + y*cfg.Height/h
			rowOff := (sy - src.Rect.Min.Y) * src.Stride
			dstOff := y * w * 4
			for x := range w {
				sx := minX + x*cfg.Width/w
				si := rowOff + (sx-src.Rect.Min.X)*4
				di := dstOff + x*4
				b.Pix[di] = src.Pix[si+2]
				b.Pix[di+1] = src.Pix[si+1]
				b.Pix[di+2] = src.Pix[si]
				b.Pix[di+3] = src.Pix[si+3]
			}
		}
	case *image.NRGBA:
		for y := range h {
			sy := minY + y*cfg.Height/h
			rowOff := (sy - src.Rect.Min.Y) * src.Stride
			dstOff := y * w * 4
			for x := range w {
				sx := minX + x*cfg.Width/w
				si := rowOff + (sx-src.Rect.Min.X)*4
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
			sy := minY + y*cfg.Height/h
			dstOff := y * w * 4
			for x := range w {
				sx := minX + x*cfg.Width/w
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
			sy := minY + y*cfg.Height/h
			dstOff := y * w * 4
			for x := range w {
				sx := minX + x*cfg.Width/w
				red, g, blue, alpha := img.At(sx, sy).RGBA()
				di := dstOff + x*4
				b.Pix[di], b.Pix[di+1], b.Pix[di+2], b.Pix[di+3] = byte(blue>>8), byte(g>>8), byte(red>>8), byte(alpha>>8)
			}
		}
	}
	return b, nil
}

// An anonymous, seekable file also supports MP4s with metadata at the end.
// No server URL, filename or API key is passed to the player.
func video(ctx context.Context, name string, data []byte, play bool) ([]byte, error) {
	fd, err := unix.MemfdCreate("reddesk-video", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "video")
	defer f.Close()
	if _, err = f.Write(data); err != nil {
		return nil, err
	}
	format := "mov"
	switch strings.ToLower(path.Ext(name)) {
	case ".webm", ".mkv":
		format = "matroska"
	case ".avi":
		format = "avi"
	}
	args := []string{"-v", "error", "-protocol_whitelist", "file", "-f", format, "-i", "/proc/self/fd/3"}
	var cmd *exec.Cmd
	if play {
		cmd = exec.CommandContext(ctx, "/usr/bin/ffplay", append([]string{"-autoexit", "-window_title", "RedDesk"}, args...)...)
	} else {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		cmd = exec.CommandContext(ctx, "/usr/bin/ffmpeg", append(args, "-frames:v", "1", "-vf", "scale=640:360:force_original_aspect_ratio=decrease", "-f", "image2pipe", "-c:v", "png", "pipe:1")...)
	}
	cmd.ExtraFiles = []*os.File{f}
	return cmd.Output()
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
		scale := max(1, float32(b.Width)/440, float32(b.Height)/340)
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
