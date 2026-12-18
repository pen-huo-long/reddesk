package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPackageIdentity(t *testing.T) {
	if _, err := os.Stat("/usr/bin/dpkg-deb"); err != nil {
		t.Skip("dpkg-deb unavailable")
	}
	for _, tc := range []struct {
		name, arch, version string
		want                bool
	}{
		{"reddesk", "amd64", "1.2.3", true},
		{"another", "amd64", "1.2.3", false},
		{"reddesk", "arm64", "1.2.3", false},
		{"reddesk", "amd64", "1.2.2", false},
	} {
		dir := t.TempDir()
		root := filepath.Join(dir, "root")
		if err := os.MkdirAll(filepath.Join(root, "DEBIAN"), 0755); err != nil {
			t.Fatal(err)
		}
		control := fmt.Sprintf("Package: %s\nVersion: %s\nArchitecture: %s\nDescription: fixture\nMaintainer: Test <test@example.invalid>\n", tc.name, tc.version, tc.arch)
		if err := os.WriteFile(filepath.Join(root, "DEBIAN/control"), []byte(control), 0644); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, "fixture.deb")
		if out, err := exec.Command("/usr/bin/dpkg-deb", "--build", root, file).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if matches(file, "v1.2.3") != tc.want {
			t.Fatal(tc)
		}
	}
}
