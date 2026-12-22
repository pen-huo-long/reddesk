//go:build linux

package updater

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
)

func SystemInstall() bool {
	path, err := os.Executable()
	return err == nil && path == systemPath
}

func installDeb(tag string, payload []byte) error {
	var stderr limitedBuffer
	cmd := exec.Command("/usr/bin/pkexec", "--disable-internal-agent", helperPath, tag)
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stderr = &stderr
	return finishDebWithDetail(tag, cmd.Run(), stderr.buf.String(), InstalledVersion, start)
}

func InstalledVersion() string {
	out, err := exec.Command("/usr/bin/dpkg-query", "-W", "-f=${db:Status-Status} ${Version}", "reddesk:amd64").Output()
	if err != nil || !strings.HasPrefix(string(out), "installed ") {
		return ""
	}
	return "v" + strings.TrimPrefix(string(out), "installed ")
}
