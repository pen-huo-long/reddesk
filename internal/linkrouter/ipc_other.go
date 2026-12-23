//go:build !linux

package linkrouter

import (
	"context"
	"io"
	"time"
)

func SocketPath() string { return "" }

func SendToRunning(string, time.Duration) bool { return false }

func Listen(context.Context, func(string)) (io.Closer, error) { return nil, nil }
