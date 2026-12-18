// Command reddesk-update runs only after explicit system authorization.
// Its only input is a version and a signed RedDesk package on stdin.
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"reddesk/internal/updater"
)

func main() {
	if len(os.Args) != 2 || os.Geteuid() != 0 {
		os.Exit(2)
	}
	os.Clearenv()
	os.Setenv("PATH", "/usr/sbin:/usr/bin:/sbin:/bin")
	os.Setenv("LC_ALL", "C")
	os.Setenv("DEBIAN_FRONTEND", "noninteractive")
	os.Setenv("HOME", "/root")
	os.Exit(upgrade(os.Stdin, os.Args[1]))
}

func upgrade(in io.Reader, tag string) int {
	data, err := updater.ReadDeb(in, tag, updater.InstalledVersion())
	if err != nil {
		return 2
	}
	dir, err := os.MkdirTemp("/var/tmp", "reddesk-")
	if err != nil {
		return 1
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "reddesk.deb")
	if os.WriteFile(path, data, 0600) != nil {
		return 1
	}
	if !matches(path, tag) {
		return 2
	}
	cmd := exec.Command("/usr/bin/apt-get", "--only-upgrade", "--no-remove", "--no-download", "--no-install-recommends", "--assume-yes", "install", path)
	if cmd.Run() != nil || updater.InstalledVersion() != tag {
		return 1
	}
	return 0
}

func matches(path, tag string) bool {
	out, err := exec.Command("/usr/bin/dpkg-deb", "-f", path, "Package", "Version", "Architecture").Output()
	want := fmt.Sprintf("Package: reddesk\nVersion: %s\nArchitecture: amd64\n", strings.TrimPrefix(tag, "v"))
	return err == nil && string(out) == want
}
