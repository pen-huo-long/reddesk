package ui

import (
	"context"
	"errors"
	"io"
	"os"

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

var downloadSlots = make(chan struct{}, 2)

// One staged file per reading view. The window hands exclusive ownership to
// a worker during playback, so cancellation cannot close a file in use.
type videoFile struct {
	file *os.File
	name string
	stop func() bool
}

func (rd *reading) dropVideo() {
	if src := rd.video; src != nil && src.stop() {
		src.close()
	}
	rd.video = nil
	rd.videoID = 0
}

type preview struct {
	busy       bool
	loadedOnce bool
	reloadGen  uint64
	message    string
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
	ctx, client, post, slots := state.read.ctx, m.MediaClient(), m.updates.post, downloadSlots
	if ctx == nil || client == nil || p.busy {
		return
	}
	p.busy = true
	var src *videoFile
	if a.Kind() == "video" {
		rd := &state.read
		if rd.videoID == a.ID && rd.video != nil && rd.video.stop() {
			src = rd.video
			rd.video = nil
		}
		rd.dropVideo()
		rd.videoID = a.ID
	}
	go func() {
		var b gfx.Bitmap
		var err error
		if a.Kind() == "video" {
			var frame []byte
			if src == nil {
				src, err = stageVideo(a.Filename, func(dst io.Writer) error {
					select {
					case slots <- struct{}{}:
					case <-ctx.Done():
						return ctx.Err()
					}
					defer func() { <-slots }()
					return client.WriteMedia(ctx, a, dst)
				})
			}
			if err == nil {
				frame, err = src.run(ctx, play)
				src.stop = context.AfterFunc(ctx, src.close)
			}
			if err != nil && !errors.Is(err, r.Status(401)) {
				err = errors.New("视频读取或处理失败，请检查格式及 FFmpeg 安装")
			}
			if err == nil && !play {
				b, err = decodePictureContext(ctx, frame)
			}
		} else {
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-slots }()
			var data []byte
			data, err = client.Media(ctx, a)
			if err == nil {
				b, err = decodePictureContext(ctx, data)
			}
		}
		accepted := post(func() {
			if ctx.Err() != nil {
				return
			}
			p.busy = false
			if src != nil {
				if err == nil && state.read.videoID == a.ID && m.lastContentKey == m.ActiveKey && m.views[m.ActiveKey] == state {
					state.read.video = src
				} else if src.stop() {
					src.close()
				}
			}
			if errors.Is(err, r.Status(401)) {
				m.Logout(err.Error())
				return
			}
			if err != nil {
				p.message = err.Error()
				return
			}
			p.message = ""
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
					if !d.images[a.ID] {
						continue
					}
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
		if !accepted && src != nil && src.stop() {
			src.close()
		}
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

// Local IDs use the negative half of the cache key space. PreviewData is
// immutable after upload staging, so decoding needs no second byte copy.
func (m *model) decodeLocalPreview(state *tabViewState, doc *richDocument, key string, raw []byte) {
	ctx := state.read.ctx
	if ctx == nil || m.updates == nil || m.updates.post == nil {
		return
	}
	post := m.updates.post
	doc.localDecoding[key] = true
	ver := doc.localVer
	go func() {
		bm, err := decodePictureContext(ctx, raw)
		if ctx.Err() != nil {
			return
		}
		post(func() {
			if ctx.Err() != nil || doc.localVer != ver {
				return
			}
			delete(doc.localDecoding, key)
			if err != nil {
				doc.localBitMap[key] = 0
				return
			}
			m.localBitmapSeq++
			bm.ID = (1 << 60) | m.localBitmapSeq
			bm.Version = 1
			id := -int(m.localBitmapSeq)
			m.mediaCache.Put(id, bm)
			doc.localBitMap[key] = id
			doc.overlayValid = false
			doc.Relayout()
		})
	}()
}
