package redmine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"
)

type Attachment struct {
	ID                    int
	Filename, Description string
	Filesize              int
	Author                Ref
	Created               string `json:"created_on"`
}

func (a Attachment) Kind() string {
	switch strings.ToLower(path.Ext(a.Filename)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return "image"
	case ".mp4", ".mov", ".webm", ".mkv", ".avi", ".m4v":
		return "video"
	}
	return ""
}

// Construct the download endpoint from the authenticated instance, never a
// content_url supplied by a document or attachment.
func (c *Client) Media(ctx context.Context, a Attachment) ([]byte, error) {
	var buf bytes.Buffer
	if err := c.WriteMedia(ctx, a, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteMedia streams into a caller-owned destination. Discard partial output on error.
func (c *Client) WriteMedia(ctx context.Context, a Attachment, dst io.Writer) error {
	if a.ID <= 0 || a.Kind() == "" {
		return errors.New("无效媒体附件")
	}
	limit := int64(16 << 20)
	client := *c.http
	if a.Kind() == "video" {
		limit = 128 << 20
		client.Timeout = 2 * time.Minute
	}
	if int64(a.Filesize) > limit {
		return fmt.Errorf("附件超过 %d MiB", limit>>20)
	}
	u := c.base.JoinPath(fmt.Sprintf("attachments/download/%d", a.ID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return errors.New("无效附件请求")
	}
	req.Header.Set("X-Redmine-API-Key", c.key)
	res, err := client.Do(req)
	if err != nil {
		return errors.New("附件读取失败")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return Status(res.StatusCode)
	}
	n, err := io.Copy(dst, io.LimitReader(res.Body, limit+1))
	if err != nil || n > limit {
		return errors.New("附件过大或读取失败")
	}
	return nil
}
