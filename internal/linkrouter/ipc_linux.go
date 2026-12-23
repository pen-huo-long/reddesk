//go:build linux

package linkrouter

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"reddesk/internal/buildinfo"
)

const maxIPCLineBytes = 4096

// SocketPath returns the per-profile Unix domain socket path for single-instance IPC.
func SocketPath() string {
	if runtimeDir := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); runtimeDir != "" {
		return filepath.Join(runtimeDir, buildinfo.Profile, "ipc.sock")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("%s-%d.sock", buildinfo.Profile, os.Getuid()))
}

// SendToRunning forwards targetURL to an already running RedDesk instance.
func SendToRunning(targetURL string, timeout time.Duration) bool {
	return sendToSocket(SocketPath(), targetURL, timeout)
}

func sendToSocket(sockPath, targetURL string, timeout time.Duration) bool {
	targetURL = strings.TrimSpace(targetURL)
	if sockPath == "" || targetURL == "" || strings.ContainsAny(targetURL, "\r\n\x00") || len(targetURL) > maxIPCLineBytes-2 {
		return false
	}
	if timeout <= 0 {
		timeout = 400 * time.Millisecond
	}
	conn, err := net.DialTimeout("unix", sockPath, timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := io.WriteString(conn, targetURL+"\n"); err != nil {
		return false
	}
	br := bufio.NewReader(io.LimitReader(conn, 64))
	resp, err := br.ReadString('\n')
	if err != nil {
		return false
	}
	return strings.TrimSpace(resp) == "OK"
}

type ipcServer struct {
	ln       net.Listener
	path     string
	once     sync.Once
	closeErr error
}

func (s *ipcServer) Close() error {
	s.once.Do(func() {
		s.closeErr = s.ln.Close()
		_ = os.Remove(s.path)
	})
	return s.closeErr
}

// Listen starts a single-instance Unix socket server. If another live instance
// already owns the socket, it returns (nil, nil) without disturbing that instance.
func Listen(ctx context.Context, onURL func(string)) (io.Closer, error) {
	return listenAt(ctx, SocketPath(), onURL)
}

func listenAt(ctx context.Context, sockPath string, onURL func(string)) (io.Closer, error) {
	dir := filepath.Dir(sockPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(sockPath); err == nil {
		if isSocketAlive(sockPath) {
			return nil, nil
		}
		if err := os.Remove(sockPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(sockPath, 0600); err != nil {
		_ = ln.Close()
		_ = os.Remove(sockPath)
		return nil, err
	}
	srv := &ipcServer{ln: ln, path: sockPath}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleIPCConn(conn, onURL)
		}
	}()
	return srv, nil
}

func isSocketAlive(sockPath string) bool {
	conn, err := net.DialTimeout("unix", sockPath, 150*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func handleIPCConn(conn net.Conn, onURL func(string)) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	br := bufio.NewReader(io.LimitReader(conn, maxIPCLineBytes))
	line, err := br.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return
	}
	raw := strings.TrimSpace(line)
	if raw == "" || strings.ContainsAny(raw, "\r\n\x00") {
		return
	}
	if onURL != nil {
		onURL(raw)
	}
	_, _ = io.WriteString(conn, "OK\n")
}
