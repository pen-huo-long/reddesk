//go:build linux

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

// Use the same Secret Service attributes with either desktop frontend.
// Never put the secret on the command line or fall back to a plaintext file.
const secretScript = `
import sys, gi
gi.require_version("Secret", "1")
from gi.repository import Secret
schema = Secret.Schema.new("org.reddesk.Session", Secret.SchemaFlags.DONT_MATCH_NAME, {"application": Secret.SchemaAttributeType.STRING})
attrs = {"application": sys.argv[2]}
if sys.argv[1] == "store":
    ok = Secret.password_store_sync(schema, attrs, Secret.COLLECTION_DEFAULT, sys.argv[3], sys.stdin.read(), None)
    sys.exit(0 if ok else 1)
elif sys.argv[1] == "clear":
    Secret.password_clear_sync(schema, attrs, None)
else:
    print(Secret.password_lookup_sync(schema, attrs, None) or "")
`

func secret(ctx context.Context, action string, data []byte) ([]byte, error) {
	return secretWithAttr(ctx, action, buildinfo.Profile, "RedDesk", data)
}

func secretWithAttr(ctx context.Context, action, appAttr, label string, data []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	args := []string{action}
	if action == "store" {
		args = append(args, "--label="+label)
	}
	args = append(args, "application", appAttr)
	cmd := exec.CommandContext(ctx, "/usr/bin/secret-tool", args...)
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		cmd = exec.CommandContext(ctx, "/usr/bin/python3", "-I", "-c", secretScript, action, appAttr, label)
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

func gitlabTokenAttr(accountKey string) string {
	return buildinfo.Profile + ":gitlab:" + accountKey
}

// LoadGitLabToken reads the GitLab PAT for accountKey from the desktop keyring.
func LoadGitLabToken(ctx context.Context, accountKey string) string {
	if accountKey == "" {
		return ""
	}
	data, err := secretWithAttr(ctx, "lookup", gitlabTokenAttr(accountKey), "RedDesk GitLab", nil)
	if err != nil {
		return ""
	}
	return string(bytes.TrimSpace(data))
}

// SaveGitLabToken writes the GitLab PAT for accountKey to the desktop keyring.
func SaveGitLabToken(ctx context.Context, accountKey, token string) error {
	if accountKey == "" {
		return errors.New("账号标识无效")
	}
	_, err := secretWithAttr(ctx, "store", gitlabTokenAttr(accountKey), "RedDesk GitLab", []byte(token))
	return err
}

// ClearGitLabToken removes the stored GitLab PAT for accountKey from the desktop keyring.
func ClearGitLabToken(ctx context.Context, accountKey string) error {
	if accountKey == "" {
		return nil
	}
	_, err := secretWithAttr(ctx, "clear", gitlabTokenAttr(accountKey), "RedDesk GitLab", nil)
	return err
}
