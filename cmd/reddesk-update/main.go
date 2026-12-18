// Command reddesk-update runs only after explicit system authorization.
// Its only input is a version and a signed RedDesk package on stdin.
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"reddesk/internal/updater"
)

const maxErrBytes = 4096

type limitedBuffer struct {
	buf bytes.Buffer
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if rem := maxErrBytes - b.buf.Len(); rem > 0 {
		b.buf.Write(p[:min(len(p), rem)])
	}
	return len(p), nil
}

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

func aptArgs(debPath, sourcesList, sourcesDir, listsDir string) []string {
	return []string{
		"-o", "Dir::Etc::sourcelist=" + sourcesList,
		"-o", "Dir::Etc::sourceparts=" + sourcesDir,
		"-o", "Dir::State::lists=" + listsDir,
		"-o", "Dpkg::Use-Pty=0",
		"--only-upgrade",
		"--no-remove",
		"--no-install-recommends",
		"--assume-yes",
		"install",
		debPath,
	}
}

func prepareOfflineApt(dir string) (sourcesList, sourcesDir, listsDir string, err error) {
	sourcesList = filepath.Join(dir, "sources.list")
	sourcesDir = filepath.Join(dir, "sources.list.d")
	listsDir = filepath.Join(dir, "lists")
	if err = os.WriteFile(sourcesList, nil, 0644); err != nil {
		return "", "", "", err
	}
	if err = os.MkdirAll(sourcesDir, 0755); err != nil {
		return "", "", "", err
	}
	if err = os.MkdirAll(filepath.Join(listsDir, "partial"), 0755); err != nil {
		return "", "", "", err
	}
	return sourcesList, sourcesDir, listsDir, nil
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
	if os.Chmod(dir, 0755) != nil {
		return 1
	}
	path := filepath.Join(dir, "reddesk.deb")
	if os.WriteFile(path, data, 0644) != nil {
		return 1
	}
	if !matches(path, tag) {
		return 2
	}
	sourcesList, sourcesDir, listsDir, err := prepareOfflineApt(dir)
	if err != nil {
		return 1
	}
	var errBuf limitedBuffer
	cmd := exec.Command("/usr/bin/apt-get", aptArgs(path, sourcesList, sourcesDir, listsDir)...)
	cmd.Stderr = &errBuf
	if cmd.Run() != nil {
		if msg := strings.TrimSpace(errBuf.buf.String()); msg != "" {
			fmt.Fprintln(os.Stderr, msg)
		}
		return 1
	}
	if updater.InstalledVersion() != tag {
		fmt.Fprintln(os.Stderr, "installed version mismatch after upgrade")
		return 1
	}
	return 0
}

func matches(path, tag string) bool {
	out, err := exec.Command("/usr/bin/dpkg-deb", "-f", path, "Package", "Version", "Architecture").Output()
	want := fmt.Sprintf("Package: reddesk\nVersion: %s\nArchitecture: amd64\n", strings.TrimPrefix(tag, "v"))
	return err == nil && string(out) == want
}
