//go:build linux

package linkrouter

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListBrowsersFiltersUnsafeEntries(t *testing.T) {
	dataDir := t.TempDir()
	appsDir := filepath.Join(dataDir, "applications")
	if err := os.MkdirAll(appsDir, 0755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(appsDir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("demo-browser.desktop", `[Desktop Entry]
Type=Application
Name=Demo Browser
Exec=/usr/bin/demo-browser %u
MimeType=x-scheme-handler/http;x-scheme-handler/https;
`)
	write("reddesk.desktop", `[Desktop Entry]
Type=Application
Name=RedDesk
Exec=/usr/bin/reddesk %u
MimeType=x-scheme-handler/reddesk;x-scheme-handler/https;
`)
	write("my-router.desktop", `[Desktop Entry]
Type=Application
Name=Wrapper
Exec=xdg-open %u
MimeType=x-scheme-handler/https;
`)
	write("hidden-browser.desktop", `[Desktop Entry]
Type=Application
Name=Hidden
NoDisplay=true
Exec=/usr/bin/hidden-browser %u
MimeType=x-scheme-handler/https;
`)
	write("reddesk-url-router.desktop", `[Desktop Entry]
Type=Application
Name=RedDesk Link Router
Exec=/usr/bin/reddesk --route %u
MimeType=x-scheme-handler/http;x-scheme-handler/https;
`)

	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_DATA_DIRS", dataDir)

	browsers := ListBrowsers()
	if len(browsers) != 1 || browsers[0].DesktopID != "demo-browser.desktop" {
		t.Fatalf("expected only demo-browser.desktop, got %+v", browsers)
	}
}

func TestOpenInFallbackBrowserRecursionGuards(t *testing.T) {
	if err := OpenInFallbackBrowser("https://example.org", Config{FallbackExec: "xdg-open %u"}); err == nil {
		t.Fatal("expected xdg-open fallback to be rejected")
	}
	if err := OpenInFallbackBrowser("https://example.org", Config{FallbackExec: "/usr/bin/reddesk %u"}); err == nil {
		t.Fatal("expected reddesk fallback to be rejected")
	}
	if err := OpenInFallbackBrowser("https://example.org", Config{FallbackExec: "gio open %u"}); err == nil {
		t.Fatal("expected gio open fallback to be rejected")
	}

	t.Setenv(routedEnvKey, "1")
	if err := OpenInFallbackBrowser("https://example.org", Config{FallbackExec: "/usr/bin/demo-browser %u"}); err == nil {
		t.Fatal("expected REDDESK_ROUTED=1 to block recursion")
	}
	if handled, _, err := RouteCLI("https://example.org"); !handled || err == nil {
		t.Fatalf("expected RouteCLI to block recursion, got handled=%v err=%v", handled, err)
	}
}
