//go:build linux

package linkrouter

import (
	"bufio"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"reddesk/internal/buildinfo"
)

const routedEnvKey = "REDDESK_ROUTED"

// Supported reports whether OS-level default-browser routing is supported here.
func Supported() bool { return true }

// RouterDesktopID returns the profile-scoped desktop entry ID for the URL router.
func RouterDesktopID() string {
	return buildinfo.Profile + "-url-router.desktop"
}

func userApplicationsDir() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		return filepath.Join(xdg, "applications")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "share", "applications")
}

func xdgApplicationDirs() []string {
	var dirs []string
	seen := make(map[string]bool)
	add := func(d string) {
		d = strings.TrimSpace(d)
		if d == "" {
			return
		}
		if !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	add(userApplicationsDir())
	if raw := strings.TrimSpace(os.Getenv("XDG_DATA_DIRS")); raw != "" {
		for _, part := range strings.Split(raw, ":") {
			if part != "" {
				add(filepath.Join(part, "applications"))
			}
		}
	} else {
		add("/usr/local/share/applications")
		add("/usr/share/applications")
		if home, err := os.UserHomeDir(); err == nil {
			add(filepath.Join(home, ".local", "share", "flatpak", "exports", "share", "applications"))
		}
		add("/var/lib/flatpak/exports/share/applications")
		add("/var/lib/snapd/desktop/applications")
	}
	return dirs
}

func routerDesktopPath() string {
	dir := userApplicationsDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, RouterDesktopID())
}

func isSelfOrUnsafeDesktop(desktopID, execLine string) bool {
	lowerID := strings.ToLower(strings.TrimSpace(desktopID))
	if lowerID == "" || strings.HasPrefix(lowerID, "reddesk") || strings.Contains(lowerID, "url-router") {
		return true
	}
	args, ok := SplitDesktopExec(execLine, "https://example.invalid")
	if !ok || len(args) == 0 {
		return true
	}
	return isUnsafeFallbackArgv(args)
}

func isUnsafeFallbackArgv(args []string) bool {
	if len(args) == 0 {
		return true
	}
	base := strings.ToLower(filepath.Base(args[0]))
	if base == "" || base == "xdg-open" || strings.HasPrefix(base, "reddesk") {
		return true
	}
	if base == "gio" && len(args) > 1 && strings.EqualFold(args[1], "open") {
		return true
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		if resolvedExe, err1 := filepath.EvalSymlinks(exe); err1 == nil {
			if resolvedArg, err2 := filepath.EvalSymlinks(args[0]); err2 == nil && resolvedExe == resolvedArg {
				return true
			}
		} else if filepath.Clean(exe) == filepath.Clean(args[0]) {
			return true
		}
	}
	return false
}

func parseDesktopEntry(path, id string) (BrowserOption, bool) {
	f, err := os.Open(path)
	if err != nil {
		return BrowserOption{}, false
	}
	defer f.Close()

	inMain := false
	var typ, name, localName, execLine, mime string
	var noDisplay, hidden bool

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inMain = line == "[Desktop Entry]"
			continue
		}
		if !inMain {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "Type":
			typ = v
		case "Name":
			name = v
		case "Name[zh_CN]":
			localName = v
		case "Exec":
			execLine = v
		case "MimeType":
			mime = v
		case "NoDisplay":
			noDisplay = strings.EqualFold(v, "true")
		case "Hidden":
			hidden = strings.EqualFold(v, "true")
		}
	}
	if typ != "Application" || noDisplay || hidden || execLine == "" {
		return BrowserOption{}, false
	}
	handlesWeb := false
	for _, m := range strings.Split(mime, ";") {
		m = strings.TrimSpace(strings.ToLower(m))
		if m == "x-scheme-handler/https" || m == "x-scheme-handler/http" {
			handlesWeb = true
			break
		}
	}
	if !handlesWeb {
		return BrowserOption{}, false
	}
	if isSelfOrUnsafeDesktop(id, execLine) {
		return BrowserOption{}, false
	}
	display := localName
	if display == "" {
		display = name
	}
	if display == "" {
		display = strings.TrimSuffix(id, ".desktop")
	}
	return BrowserOption{
		DesktopID: id,
		Name:      display,
		Exec:      execLine,
	}, true
}

// CurrentSystemBrowser queries the system default web browser desktop ID.
func CurrentSystemBrowser() string {
	if out, err := exec.Command("xdg-settings", "get", "default-web-browser").Output(); err == nil {
		if id := strings.TrimSpace(string(out)); id != "" {
			return id
		}
	}
	if out, err := exec.Command("xdg-mime", "query", "default", "x-scheme-handler/https").Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

// IsRouterDefault reports whether this profile's URL router is the system default browser.
func IsRouterDefault() bool {
	return strings.EqualFold(CurrentSystemBrowser(), RouterDesktopID())
}

// ListBrowsers discovers installed real web browsers and excludes RedDesk itself.
func ListBrowsers() []BrowserOption {
	seen := make(map[string]bool)
	var out []BrowserOption
	for _, dir := range xdgApplicationDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".desktop") {
				continue
			}
			id := ent.Name()
			if seen[id] {
				continue
			}
			opt, ok := parseDesktopEntry(filepath.Join(dir, id), id)
			if !ok {
				continue
			}
			seen[id] = true
			out = append(out, opt)
		}
	}
	current := CurrentSystemBrowser()
	sort.Slice(out, func(i, j int) bool {
		ci := strings.EqualFold(out[i].DesktopID, current)
		cj := strings.EqualFold(out[j].DesktopID, current)
		if ci != cj {
			return ci
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func escapeDesktopExecArg(arg string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(arg); i++ {
		ch := arg[i]
		if ch == '"' || ch == '\\' || ch == '`' || ch == '$' {
			b.WriteByte('\\')
		}
		if ch == '%' {
			b.WriteString("%%")
			continue
		}
		b.WriteByte(ch)
	}
	b.WriteByte('"')
	return b.String()
}

func writeRouterDesktop(exePath string) error {
	exePath = strings.TrimSpace(exePath)
	if exePath == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return err
		}
	}
	if abs, err := filepath.Abs(exePath); err == nil {
		exePath = abs
	}
	dest := routerDesktopPath()
	if dest == "" {
		return errors.New("无法定位用户应用目录")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	content := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=%s Link Router
Name[zh_CN]=%s 链接分流器
Comment=Open matching Redmine links in %s and forward others to your browser
Comment[zh_CN]=在 %s 中打开匹配的 Redmine 链接，其余网页转发至默认浏览器
Exec=%s --route %%u
Icon=reddesk
Terminal=false
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;x-scheme-handler/reddesk;
`, buildinfo.Title, buildinfo.Title, buildinfo.Title, buildinfo.Title, escapeDesktopExecArg(exePath))
	if err := os.WriteFile(dest, []byte(content), 0644); err != nil {
		return err
	}
	if err := exec.Command("update-desktop-database", filepath.Dir(dest)).Run(); err != nil {
		// update-desktop-database is optional on minimal environments.
		_ = err
	}
	return nil
}

// RefreshRouterDesktopIfEnabled updates the Exec path in the router desktop file
// when portable updates or binary moves occur.
func RefreshRouterDesktopIfEnabled(exePath string) {
	cfg := Load()
	if !cfg.Enabled || !IsRouterDefault() {
		return
	}
	_ = writeRouterDesktop(exePath)
}

func findBrowser(desktopID string) (BrowserOption, bool) {
	for _, b := range ListBrowsers() {
		if strings.EqualFold(b.DesktopID, desktopID) {
			return b, true
		}
	}
	return BrowserOption{}, false
}

// Enable writes the router desktop entry, sets it as the default browser,
// and saves cfg with Enabled=true.
func Enable(cfg Config, exePath string) (Config, error) {
	browsers := ListBrowsers()
	if len(browsers) == 0 {
		return cfg, errors.New("未检测到可用的系统浏览器，无法启用分流器")
	}
	var chosen BrowserOption
	found := false
	for _, b := range browsers {
		if strings.EqualFold(b.DesktopID, cfg.FallbackDesktop) {
			chosen = b
			found = true
			break
		}
	}
	if !found {
		return cfg, errors.New("请先选择一个有效的回退浏览器")
	}
	if isSelfOrUnsafeDesktop(chosen.DesktopID, chosen.Exec) {
		return cfg, errors.New("不能选择 RedDesk 自身或 xdg-open 作为回退浏览器")
	}
	cfg.FallbackDesktop = chosen.DesktopID
	cfg.FallbackName = chosen.Name
	cfg.FallbackExec = chosen.Exec
	cfg.Enabled = true

	if err := writeRouterDesktop(exePath); err != nil {
		return cfg, err
	}
	id := RouterDesktopID()
	if err := exec.Command("xdg-settings", "set", "default-web-browser", id).Run(); err != nil {
		// Fallback to xdg-mime when xdg-settings is unsupported on custom desktops.
		if merr := exec.Command("xdg-mime", "default", id, "x-scheme-handler/https").Run(); merr != nil {
			return cfg, fmt.Errorf("设置系统默认浏览器失败：%w", err)
		}
	}
	_ = exec.Command("xdg-mime", "default", id, "x-scheme-handler/http").Run()
	_ = exec.Command("xdg-mime", "default", id, "x-scheme-handler/https").Run()
	_ = exec.Command("xdg-mime", "default", id, "x-scheme-handler/reddesk").Run()
	if err := Save(cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Disable restores the fallback browser as default, removes the router desktop
// entry, and persists Enabled=false.
func Disable(cfg Config) (Config, error) {
	target := strings.TrimSpace(cfg.FallbackDesktop)
	if target == "" || isSelfOrUnsafeDesktop(target, cfg.FallbackExec) {
		if browsers := ListBrowsers(); len(browsers) > 0 {
			target = browsers[0].DesktopID
			cfg.FallbackDesktop = browsers[0].DesktopID
			cfg.FallbackName = browsers[0].Name
			cfg.FallbackExec = browsers[0].Exec
		}
	}
	if target != "" {
		_ = exec.Command("xdg-settings", "set", "default-web-browser", target).Run()
		_ = exec.Command("xdg-mime", "default", target, "x-scheme-handler/http").Run()
		_ = exec.Command("xdg-mime", "default", target, "x-scheme-handler/https").Run()
	}
	if dest := routerDesktopPath(); dest != "" {
		_ = os.Remove(dest)
		_ = exec.Command("update-desktop-database", filepath.Dir(dest)).Run()
	}
	cfg.Enabled = false
	if err := Save(cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// ShouldBypassXDGOpen reports whether external opens must skip xdg-open to
// avoid looping back into RedDesk's own URL router.
func ShouldBypassXDGOpen() bool {
	return Load().Enabled || IsRouterDefault()
}

// OpenInFallbackBrowser launches rawURL directly in the configured fallback browser.
func OpenInFallbackBrowser(rawURL string, cfg Config) error {
	if os.Getenv(routedEnvKey) == "1" {
		return errors.New("检测到链接分流递归，已阻止重复拉起浏览器")
	}
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || strings.ContainsAny(rawURL, "\r\n\x00") {
		return errors.New("链接地址无效")
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return errors.New("仅支持转发有效的 HTTP/HTTPS 链接")
	}
	execLine := strings.TrimSpace(cfg.FallbackExec)
	if execLine == "" && cfg.FallbackDesktop != "" {
		if b, ok := findBrowser(cfg.FallbackDesktop); ok {
			execLine = b.Exec
		}
	}
	if execLine == "" {
		if browsers := ListBrowsers(); len(browsers) > 0 {
			execLine = browsers[0].Exec
		}
	}
	args, ok := SplitDesktopExec(execLine, u.String())
	if !ok || isUnsafeFallbackArgv(args) {
		return errors.New("未找到安全的回退浏览器，请在「设置 → 外部链接」中重新选择")
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), routedEnvKey+"=1")
	return cmd.Start()
}

// RouteCLI processes a --route <url> invocation before initializing the GUI.
// Returns (true, "", err) when handled without starting a new window, or
// (false, targetURL, nil) when the caller should launch the GUI and open targetURL.
func RouteCLI(rawURL string) (handled bool, openInAppURL string, err error) {
	if os.Getenv(routedEnvKey) == "1" {
		return true, "", errors.New("检测到链接分流递归，已终止")
	}
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return true, "", nil
	}
	cfg := Load()
	target, ok := ParseTargetURL(rawURL, cfg.BaseURL)
	if !ok {
		if strings.HasPrefix(strings.ToLower(rawURL), "reddesk://") {
			return true, "", errors.New("不支持或非当前实例的 reddesk:// 链接")
		}
		return true, "", OpenInFallbackBrowser(rawURL, cfg)
	}
	if SendToRunning(target, 400*time.Millisecond) {
		return true, "", nil
	}
	return false, target, nil
}
