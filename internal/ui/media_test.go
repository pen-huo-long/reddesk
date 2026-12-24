package ui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	r "reddesk/internal/redmine"
)

func TestMarkup(t *testing.T) {
	for src, want := range map[string]string{
		"h2. 描述\r\nbq. 备注":      "## 描述\n> 备注",
		"!a b.png!":             "![a b.png](a%20b.png)",
		"*粗体* @code@":           "**粗体** `code`",
		"<pre>\nh1. 原文\n</pre>": "```\nh1. 原文\n```",
		"<pre><code class=\"shell\">\necho ok\n</code></pre>":         "```shell\necho ok\n```",
		"<pre><code class='text'>line 1</code></pre>":                 "```text\nline 1\n```",
		"<pre>\n<code class=\"go\">\nfmt.Println(1)\n</code>\n</pre>": "```go\nfmt.Println(1)\n```",
		"<pre><code>plain</code></pre>":                               "```\nplain\n```",
		"```go\n!a.png!\n```":                                         "\\`\\`\\`go\n![a.png](a.png)\n\\`\\`\\`",
		"![demo](img.png)":                                            "!\\[demo\\](img.png)",
	} {
		if got := markup(src); got != want {
			t.Errorf("%q -> %q, want %q", src, got, want)
		}
	}
	for src, want := range map[string]string{
		"```go\n!a.png!\n```": "```go\n!a.png!\n```",
		"![demo](img.png)":    "![demo](img.png)",
	} {
		if got := markupWithContext(src, richContext{allowMarkdown: true}); got != want {
			t.Errorf("allowMarkdown %q -> %q, want %q", src, got, want)
		}
	}
}

func TestPicture(t *testing.T) {
	if _, err := decodePicture([]byte("invalid")); err == nil {
		t.Fatal("invalid image accepted")
	}
	var buf bytes.Buffer
	pic := image.NewRGBA(image.Rect(0, 0, 1, 1))
	pic.SetRGBA(0, 0, color.RGBA{1, 2, 3, 255})
	if err := png.Encode(&buf, pic); err != nil {
		t.Fatal(err)
	}
	b, err := decodePicture(buf.Bytes())
	if err != nil || !bytes.Equal(b.Pix, []byte{3, 2, 1, 255}) {
		t.Fatal(b, err)
	}
}

func TestVideoFrame(t *testing.T) {
	video := func(ctx context.Context, name string, data []byte, play bool) ([]byte, error) {
		src, err := stageVideo(name, func(w io.Writer) error { _, err := w.Write(data); return err })
		if err != nil {
			return nil, err
		}
		defer src.close()
		return src.run(ctx, play)
	}
	if _, err := os.Stat("/usr/bin/ffmpeg"); err != nil {
		t.Skip("FFmpeg unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "/usr/bin/ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=red:s=80x40:d=0.2", "-c:v", "mpeg4", "-movflags", "frag_keyframe+empty_moov", "-f", "mp4", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	frame, err := video(ctx, "x.mp4", data, false)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := decodePicture(frame); err != nil || b.Width != 2*b.Height {
		t.Fatal(err, b.Width, b.Height)
	}
	if os.Getenv("REDDESK_TEST_PLAYER") == "1" {
		if _, err := video(ctx, "x.mp4", data, true); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMediaBitmapCacheLRU(t *testing.T) {
	c := newMediaBitmapCache(100)
	mk := func(id uint64, sz int) gfx.Bitmap {
		return gfx.Bitmap{ID: id, Version: 1, Width: 1, Height: sz / 4, Stride: 4, Pix: make([]byte, sz)}
	}
	c.Put(1, mk(1, 40))
	c.Put(2, mk(2, 40))
	if c.Len() != 2 || c.Bytes() != 80 {
		t.Fatalf("unexpected cache state: len=%d bytes=%d", c.Len(), c.Bytes())
	}
	// 访问 1，提升到最近使用，淘汰时应先移除 2
	if _, ok := c.Get(1); !ok {
		t.Fatal("expected hit for id 1")
	}
	c.Put(3, mk(3, 40))
	if _, ok := c.Get(2); ok {
		t.Fatal("expected id 2 to be evicted")
	}
	if _, ok := c.Get(1); !ok {
		t.Fatal("expected id 1 retained")
	}
	if _, ok := c.Get(3); !ok {
		t.Fatal("expected id 3 retained")
	}
	if c.Bytes() != 80 {
		t.Fatalf("expected bytes=80, got %d", c.Bytes())
	}
	c.Clear()
	if c.Len() != 0 || c.Bytes() != 0 {
		t.Fatalf("expected empty cache after clear, len=%d bytes=%d", c.Len(), c.Bytes())
	}
}

func TestDecodePictureFastPathsAndResize(t *testing.T) {
	// 长截图 1000x2000 应保留原始分辨率，不再被压成 360x720
	tall := image.NewRGBA(image.Rect(0, 0, 1000, 2000))
	tall.SetRGBA(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var tallBuf bytes.Buffer
	if err := png.Encode(&tallBuf, tall); err != nil {
		t.Fatal(err)
	}
	tbm, err := decodePicture(tallBuf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if tbm.Width != 1000 || tbm.Height != 2000 {
		t.Fatalf("expected tall screenshot preserved at 1000x2000, got %dx%d", tbm.Width, tbm.Height)
	}
	if !bytes.Equal(tbm.Pix[:4], []byte{30, 20, 10, 255}) {
		t.Fatalf("unexpected BGRA pixel: %v", tbm.Pix[:4])
	}

	// 超大棋盘图 4096x2048 应按 2048 宽上限等比缩半到 2048x1024，且区域平均得中灰（非纯黑/纯白跳变）
	big := image.NewRGBA(image.Rect(0, 0, 4096, 2048))
	for y := range 2048 {
		for x := range 4096 {
			c := color.RGBA{R: 255, G: 255, B: 255, A: 255}
			if (x+y)%2 == 0 {
				c = color.RGBA{R: 0, G: 0, B: 0, A: 255}
			}
			big.SetRGBA(x, y, c)
		}
	}
	var rgbaBuf bytes.Buffer
	if err := png.Encode(&rgbaBuf, big); err != nil {
		t.Fatal(err)
	}
	bm, err := decodePicture(rgbaBuf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if bm.Width != 2048 || bm.Height != 1024 {
		t.Fatalf("expected 2048x1024, got %dx%d", bm.Width, bm.Height)
	}
	if bm.Width*bm.Height > maxPreviewPixels {
		t.Fatalf("expected pixels <= %d, got %d", maxPreviewPixels, bm.Width*bm.Height)
	}
	if got := bm.Pix[0]; got < 120 || got > 136 {
		t.Fatalf("expected smoothed gray from box filter (~128), got %d", got)
	}

	// NRGBA 半透明预乘
	nrgba := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	nrgba.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 128})
	var nrgbaBuf bytes.Buffer
	if err := png.Encode(&nrgbaBuf, nrgba); err != nil {
		t.Fatal(err)
	}
	nbm, err := decodePicture(nrgbaBuf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	r0, g0, b0, a0 := nrgba.At(0, 0).RGBA()
	want := []byte{byte(b0 >> 8), byte(g0 >> 8), byte(r0 >> 8), byte(a0 >> 8)}
	if !bytes.Equal(nbm.Pix[:4], want) {
		t.Fatalf("NRGBA mismatch: got %v want %v", nbm.Pix[:4], want)
	}

	// JPEG (YCbCr)
	src := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			src.SetRGBA(x, y, color.RGBA{R: 240, G: 40, B: 40, A: 255})
		}
	}
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, src, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	jbm, err := decodePicture(jpgBuf.Bytes())
	if err != nil || jbm.Width != 8 || jbm.Height != 8 || jbm.Pix[3] != 255 {
		t.Fatalf("unexpected JPEG decode: err=%v w=%d h=%d a=%d", err, jbm.Width, jbm.Height, jbm.Pix[3])
	}
}

func TestPreviewReloadsAfterLRUEvictionWithoutLoop(t *testing.T) {
	m, _, _ := buildConfig(t.Context(), "", "", nil)
	st := &tabViewState{
		enterGen: 1,
		read: reading{
			previews: make(map[int]*preview),
		},
	}
	att := r.Attachment{ID: 42, Filename: "shot.png"}
	// 首次写入缓存并获取 preview，模拟图片曾成功加载
	m.mediaCache.Put(42, gfx.Bitmap{ID: 42, Version: 1, Width: 2, Height: 2, Stride: 8, Pix: make([]byte, 16)})
	p := m.previewFor(st, att)
	if !p.loadedOnce || p.reloadGen != 1 {
		t.Fatalf("expected loadedOnce=true reloadGen=1, got loadedOnce=%v reloadGen=%d", p.loadedOnce, p.reloadGen)
	}
	// 模拟被 LRU 淘汰：同一次停留（enterGen 未变）不重复触发重载
	m.mediaCache.Clear()
	_ = m.previewFor(st, att)
	if p.reloadGen != 1 {
		t.Fatalf("expected no reload within same enterGen, got %d", p.reloadGen)
	}
	// 切换回该 Tab（enterGen 递增）后，应触发一次重载（更新 reloadGen=2）
	st.enterGen++
	_ = m.previewFor(st, att)
	if p.reloadGen != 2 {
		t.Fatalf("expected reloadGen=2 after re-entering tab, got %d", p.reloadGen)
	}
}

func TestDecodeReservationCancellation(t *testing.T) {
	release, err := acquireDecode(t.Context(), 2)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := acquireDecode(ctx, 1); err != context.Canceled {
		t.Fatal("queued decode ignored cancellation")
	}
	release()
	ctx, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	release, err = acquireDecode(ctx, 2)
	if err != nil {
		t.Fatal("leaked decode capacity")
	}
	release()
}

func TestHalfSizePremultiplied(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	src.SetNRGBA(1, 1, color.NRGBA{B: 255, A: 255})
	src.SetNRGBA(0, 1, color.NRGBA{G: 255})
	dst := gfx.Bitmap{Width: 1, Height: 1, Stride: 4, Pix: make([]byte, 4)}
	halfSize(&dst, src.Pix, src.Stride, true)
	if !bytes.Equal(dst.Pix, []byte{64, 0, 32, 96}) {
		t.Fatalf("premultiplied pixel %v", dst.Pix)
	}
}

func BenchmarkMediaCacheHits(b *testing.B) {
	c := newMediaBitmapCache(0)
	for i := 1; i <= 4096; i++ {
		c.Put(i, gfx.Bitmap{Width: 1, Height: 1, Stride: 4, Pix: make([]byte, 4)})
	}
	b.ResetTimer()
	for i := range b.N {
		if _, ok := c.Get(i%4096 + 1); !ok {
			b.Fatal("unexpected miss")
		}
	}
}

func TestMediaCacheReplacementAndBudget(t *testing.T) {
	c := newMediaBitmapCache(16)
	put := func(id, n int) { c.Put(id, gfx.Bitmap{Width: 1, Height: n / 4, Stride: 4, Pix: make([]byte, n)}) }
	put(-1, 8)
	put(1, 8)
	put(-1, 4)
	put(2, 8)
	if _, ok := c.Get(1); ok || c.Bytes() != 12 {
		t.Fatal("replacement should promote the local image and update its cost")
	}
	put(-1, 20)
	if _, ok := c.Get(-1); ok || c.Bytes() != 8 || c.Len() != 1 {
		t.Fatal("oversized replacement retained stale image or evicted unrelated entry")
	}
	c.Clear()
	put(3, 16)
	if _, ok := c.Get(3); !ok || c.Bytes() != 16 {
		t.Fatal("cache unusable after clear")
	}
}
