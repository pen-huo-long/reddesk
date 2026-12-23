//go:build !linux

package linkrouter

import (
	"errors"
	"strings"
	"time"
)

func Supported() bool { return false }

func RouterDesktopID() string { return "" }

func CurrentSystemBrowser() string { return "" }

func IsRouterDefault() bool { return false }

func ListBrowsers() []BrowserOption { return nil }

func RefreshRouterDesktopIfEnabled(string) {}

func Enable(cfg Config, _ string) (Config, error) {
	return cfg, errors.New("当前平台暂不支持系统级默认浏览器分流")
}

func Disable(cfg Config) (Config, error) {
	cfg.Enabled = false
	_ = Save(cfg)
	return cfg, nil
}

func ShouldBypassXDGOpen() bool { return false }

func OpenInFallbackBrowser(string, Config) error {
	return errors.New("当前平台暂不支持回退浏览器转发")
}

func RouteCLI(rawURL string) (handled bool, openInAppURL string, err error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return true, "", nil
	}
	cfg := Load()
	target, ok := ParseTargetURL(rawURL, cfg.BaseURL)
	if !ok {
		return true, "", errors.New("不支持或非当前实例的链接")
	}
	if SendToRunning(target, 400*time.Millisecond) {
		return true, "", nil
	}
	return false, target, nil
}
