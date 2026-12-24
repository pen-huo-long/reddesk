//go:build !linux

package ui

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"
)

func stageVideo(name string, write func(io.Writer) error) (*videoFile, error) {
	ext := strings.ToLower(path.Ext(name))
	if ext != ".mp4" && ext != ".mov" && ext != ".webm" && ext != ".mkv" && ext != ".avi" {
		ext = ".mp4"
	}
	f, err := os.CreateTemp("", "reddesk-video-*"+ext)
	if err != nil {
		return nil, err
	}
	tmpPath := f.Name()

	if err = write(f); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return nil, err
	}
	if err = f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, err
	}
	return &videoFile{name: tmpPath}, nil
}

func (src *videoFile) close() { _ = os.Remove(src.name) }

func (src *videoFile) run(ctx context.Context, play bool) ([]byte, error) {
	tmpPath := src.name
	if play {
		ffplay, err := exec.LookPath("ffplay")
		if err != nil {
			return nil, err
		}
		cmd := exec.CommandContext(ctx, ffplay, "-v", "error", "-autoexit", "-window_title", "RedDesk", tmpPath)
		return cmd.Output()
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-i", tmpPath, "-frames:v", "1", "-vf", "scale=640:360:force_original_aspect_ratio=decrease", "-f", "image2pipe", "-c:v", "png", "pipe:1")
	return cmd.Output()
}
