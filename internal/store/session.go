package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"time"

	"reddesk/internal/buildinfo"
)

type Session struct{ Base, Key string }

// Use the same Secret Service attributes with either desktop frontend.
// Never put the secret on the command line or fall back to a plaintext file.
const secretScript = `
import sys, gi
gi.require_version("Secret", "1")
from gi.repository import Secret
schema = Secret.Schema.new("org.reddesk.Session", Secret.SchemaFlags.DONT_MATCH_NAME, {"application": Secret.SchemaAttributeType.STRING})
attrs = {"application": sys.argv[2]}
if sys.argv[1] == "store":
    ok = Secret.password_store_sync(schema, attrs, Secret.COLLECTION_DEFAULT, "RedDesk", sys.stdin.read(), None)
    sys.exit(0 if ok else 1)
elif sys.argv[1] == "clear":
    Secret.password_clear_sync(schema, attrs, None)
else:
    print(Secret.password_lookup_sync(schema, attrs, None) or "")
`

func secret(ctx context.Context, action string, data []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	args := []string{action}
	if action == "store" {
		args = append(args, "--label=RedDesk")
	}
	args = append(args, "application", buildinfo.Profile)
	cmd := exec.CommandContext(ctx, "/usr/bin/secret-tool", args...)
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		cmd = exec.CommandContext(ctx, "/usr/bin/python3", "-I", "-c", secretScript, action, buildinfo.Profile)
		cmd.Stdin = bytes.NewReader(data)
		return cmd.Output()
	}
	return out, err
}

func Restore(ctx context.Context) Session {
	data, err := secret(ctx, "lookup", nil)
	var s Session
	if err != nil || json.Unmarshal(data, &s) != nil || s.Base == "" || s.Key == "" {
		return Session{}
	}
	return s
}
func (s Session) Save(ctx context.Context) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = secret(ctx, "store", data)
	return err
}
func Forget(ctx context.Context) error {
	_, err := secret(ctx, "clear", nil)
	return err
}
