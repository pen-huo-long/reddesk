//go:build linux

package ui

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// An anonymous, seekable file also supports MP4s with metadata at the end.
// No server URL, filename or API key is passed to the player.
func stageVideo(name string, write func(io.Writer) error) (*videoFile, error) {
	fd, err := unix.MemfdCreate("reddesk-video", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "video")
	if err = write(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return &videoFile{file: f, name: name}, nil
}

func (src *videoFile) close() { _ = src.file.Close() }

func (src *videoFile) run(ctx context.Context, play bool) ([]byte, error) {
	name, f := src.name, src.file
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
