package workbench

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	r "reddesk/internal/redmine"
)

type DraftAttachment struct {
	ID          uint64
	Path        string
	Filename    string
	Size        int64
	Token       string
	ContentType string
	Uploading   bool
	Err         string
	PreviewData []byte
}

func isImageFilename(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	default:
		return false
	}
}

// LocalImages returns preview image bytes from draft attachments keyed by filename
// together with a stable content signature so caches invalidate on replacement.
func LocalImages(list []DraftAttachment) (map[string][]byte, int) {
	var out map[string][]byte
	sig := 0
	for _, a := range list {
		if len(a.PreviewData) > 0 && a.Filename != "" {
			if out == nil {
				out = make(map[string][]byte)
			}
			out[a.Filename] = a.PreviewData
			sig = sig*31 + int(a.ID)*17 + len(a.PreviewData)
			if sig == 0 {
				sig = len(a.PreviewData)
			}
		}
	}
	return out, sig
}

func hasUploading(list []DraftAttachment) bool {
	for _, a := range list {
		if a.Uploading {
			return true
		}
	}
	return false
}

func collectUploadTokens(list []DraftAttachment) ([]r.UploadToken, error) {
	var uploads []r.UploadToken
	for _, a := range list {
		if a.Err != "" || strings.TrimSpace(a.Token) == "" {
			return nil, errors.New("存在未就绪的附件，请先重试或移除")
		}
		uploads = append(uploads, r.UploadToken{
			Token:       a.Token,
			Filename:    a.Filename,
			ContentType: a.ContentType,
		})
	}
	return uploads, nil
}

// ── 附件上传（本地路径 & 剪贴板内存字节） ─────────────────────────────────────────

func (m *Model) startUploadFor(attachments func() *[]DraftAttachment, id uint64, filePath string) {
	c := m.client
	if c == nil {
		return
	}
	post := m.post
	ctx := m.ctx
	go func() {
		info, err := os.Stat(filePath)
		if err != nil {
			err = errors.New("无法读取所选文件")
		} else if info.IsDir() {
			err = errors.New("不支持直接上传目录")
		} else if info.Size() > r.MaxUploadBytes {
			err = errors.New("附件超过 50 MiB 上限")
		}
		var data []byte
		if err == nil {
			data, err = os.ReadFile(filePath)
			if err != nil {
				err = errors.New("读取文件内容失败")
			}
		}
		var previewBytes []byte
		if isImageFilename(filePath) && len(data) > 0 && len(data) <= 12<<20 {
			previewBytes = data
			// 先回填本地预览字节，不等网络上传完成即可在编辑预览中显示
			size := info.Size()
			post(func() {
				if m.client != c {
					return
				}
				listPtr := attachments()
				if listPtr == nil {
					return
				}
				list := *listPtr
				idx := slices.IndexFunc(list, func(a DraftAttachment) bool { return a.ID == id })
				if idx < 0 {
					return
				}
				if list[idx].Size == 0 {
					list[idx].Size = size
				}
				list[idx].PreviewData = previewBytes
			})
		}
		var tok r.UploadToken
		if err == nil {
			tok, err = c.UploadAttachment(ctx, filepath.Base(filePath), data)
		}
		post(func() {
			if m.client != c {
				return
			}
			listPtr := attachments()
			if listPtr == nil {
				return
			}
			list := *listPtr
			idx := slices.IndexFunc(list, func(a DraftAttachment) bool { return a.ID == id })
			if idx < 0 {
				return
			}
			list[idx].Uploading = false
			if info != nil && !info.IsDir() {
				list[idx].Size = info.Size()
			}
			if len(previewBytes) > 0 {
				list[idx].PreviewData = previewBytes
			}
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				list[idx].Err = err.Error()
				return
			}
			list[idx].Token = tok.Token
			list[idx].ContentType = tok.ContentType
			list[idx].Err = ""
		})
	}()
}

func (m *Model) startUploadBytesFor(attachments func() *[]DraftAttachment, id uint64, filename string, data []byte) {
	c := m.client
	if c == nil {
		return
	}
	post := m.post
	ctx := m.ctx
	go func() {
		var err error
		if len(data) == 0 {
			err = errors.New("剪贴板内容为空")
		} else if len(data) > r.MaxUploadBytes {
			err = errors.New("附件超过 50 MiB 上限")
		}
		var tok r.UploadToken
		if err == nil {
			tok, err = c.UploadAttachment(ctx, filename, data)
		}
		post(func() {
			if m.client != c {
				return
			}
			listPtr := attachments()
			if listPtr == nil {
				return
			}
			list := *listPtr
			idx := slices.IndexFunc(list, func(a DraftAttachment) bool { return a.ID == id })
			if idx < 0 {
				return
			}
			list[idx].Uploading = false
			if err != nil {
				if errors.Is(err, r.Status(401)) {
					m.Logout(err.Error())
					return
				}
				list[idx].Err = err.Error()
				return
			}
			list[idx].Token = tok.Token
			list[idx].ContentType = tok.ContentType
			list[idx].Err = ""
		})
	}()
}
