package ui

import (
	"errors"
	"net/url"
	"os/exec"
	"runtime"
	"strings"

	"reddesk/internal/linkrouter"
)

var openExternalURL = defaultOpenURL

func defaultOpenURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return errors.New("链接地址无效")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return errors.New("仅支持在浏览器中打开安全的 HTTPS 链接")
	}
	switch runtime.GOOS {
	case "linux":
		if linkrouter.ShouldBypassXDGOpen() {
			return linkrouter.OpenInFallbackBrowser(u.String(), linkrouter.Load())
		}
		return exec.Command("xdg-open", u.String()).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", u.String()).Start()
	case "darwin":
		return exec.Command("open", u.String()).Start()
	default:
		return errors.New("当前平台暂不支持自动打开浏览器")
	}
}

func (m *model) openExternal(raw string) {
	if err := openExternalURL(raw); err != nil {
		m.Message = "无法在浏览器中打开：" + err.Error()
	}
}
