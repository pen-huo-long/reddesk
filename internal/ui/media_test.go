package ui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"testing"
	"time"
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
