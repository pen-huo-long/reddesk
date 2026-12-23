//go:build linux

package linkrouter

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIPCLinuxSocketLifecycle(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "sub", "ipc.sock")

	received := make(chan string, 4)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	srv, err := listenAt(ctx, sock, func(raw string) {
		received <- raw
	})
	if err != nil || srv == nil {
		t.Fatalf("listenAt failed: srv=%v err=%v", srv, err)
	}
	defer srv.Close()

	info, err := os.Stat(sock)
	if err != nil {
		t.Fatalf("stat socket: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Fatalf("socket perm = %o, want 0600", perm)
	}

	// Second listener while first is alive must not replace it.
	srv2, err := listenAt(ctx, sock, func(string) {})
	if err != nil || srv2 != nil {
		t.Fatalf("expected (nil, nil) for live socket, got (%v, %v)", srv2, err)
	}

	want := "https://example.org/redmine/issues/8042#note-3"
	if !sendToSocket(sock, want, time.Second) {
		t.Fatal("sendToSocket returned false")
	}
	select {
	case got := <-received:
		if got != want {
			t.Fatalf("received %q, want %q", got, want)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for IPC URL")
	}

	if err := srv.Close(); err != nil {
		t.Fatalf("close server: %v", err)
	}
	if _, err := os.Stat(sock); !os.IsNotExist(err) {
		t.Fatalf("expected socket removed after Close, got err=%v", err)
	}

	// Stale socket file should be cleaned up and replaced cleanly.
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("create stale socket: %v", err)
	}
	// Replace listener with an inactive file so Dial fails like a crashed process.
	_ = ln.Close()
	if err := os.WriteFile(sock, nil, 0600); err != nil {
		t.Fatalf("create stale placeholder: %v", err)
	}
	srv3, err := listenAt(ctx, sock, func(raw string) {
		received <- raw
	})
	if err != nil || srv3 == nil {
		t.Fatalf("expected stale socket replaced, got (%v, %v)", srv3, err)
	}
	defer srv3.Close()
	if !sendToSocket(sock, want, time.Second) {
		t.Fatal("sendToSocket after stale recovery returned false")
	}
}
