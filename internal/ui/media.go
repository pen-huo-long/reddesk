package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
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

type preview struct {
	bitmap  gfx.Bitmap
	video   []byte
	busy    bool
	message string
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
	scale := max(1, float64(cfg.Width)/1280, float64(cfg.Height)/960)
	w, h := max(1, int(float64(cfg.Width)/scale)), max(1, int(float64(cfg.Height)/scale))
	b := gfx.Bitmap{Width: w, Height: h, Stride: w * 4, Pix: make([]byte, w*h*4)}
	for y := range h {
		for x := range w {
			red, g, blue, alpha := img.At(x*cfg.Width/w, y*cfg.Height/h).RGBA()
			i := (y*w + x) * 4
			b.Pix[i], b.Pix[i+1], b.Pix[i+2], b.Pix[i+3] = byte(blue>>8), byte(g>>8), byte(red>>8), byte(alpha>>8)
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

func (m *model) previewFor(state *tabViewState, a r.Attachment) *preview {
	if p := state.read.previews[a.ID]; p != nil {
		return p
	}
	p := &preview{}
	state.read.previews[a.ID] = p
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
				}
				p.bitmap = b
				for _, d := range state.read.docs {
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
	if b := p.bitmap; b.Width > 0 {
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
	if p.bitmap.Width == 0 {
		if components.Secondary("加载预览") {
			m.loadMedia(state, a, p, false)
		}
	} else if a.Kind() == "video" && components.Secondary("播放视频") {
		m.loadMedia(state, a, p, true)
	}
}
