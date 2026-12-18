package store

import (
	"os"
	"os/exec"
	"testing"
)

// Run the integration test in a disposable Secret Service, never the desktop bus.
func TestSession(t *testing.T) {
	if os.Getenv("REDDESK_ISOLATED_KEYRING") == "child" {
		s := Session{"https://example.invalid/redmine", "synthetic"}
		if err := s.Save(t.Context()); err != nil {
			t.Fatal(err)
		}
		if Restore(t.Context()) != s {
			t.Fatal("restore failed")
		}
		if err := Forget(t.Context()); err != nil {
			t.Fatal(err)
		}
		if Restore(t.Context()) != (Session{}) {
			t.Fatal("session retained")
		}
		return
	}
	if os.Getenv("REDDESK_TEST_KEYRING") != "1" {
		t.Skip("requires isolated D-Bus and GNOME Keyring")
	}
	home := t.TempDir()
	cmd := exec.CommandContext(t.Context(), "dbus-run-session", "--", "sh", "-ec", `
 printf synthetic | gnome-keyring-daemon --unlock --components=secrets
 exec "$1" -test.run '^TestSession$'
 `, "test", os.Args[0])
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + home, "XDG_RUNTIME_DIR=" + home, "XDG_DATA_HOME=" + home, "REDDESK_ISOLATED_KEYRING=child"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
}
