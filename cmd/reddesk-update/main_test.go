package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

func TestAptArgs(t *testing.T) {
	args := aptArgs("/var/tmp/reddesk-1/reddesk.deb", "/var/tmp/reddesk-1/sources.list", "/var/tmp/reddesk-1/sources.list.d", "/var/tmp/reddesk-1/lists")
	if slices.Contains(args, "--no-download") {
		t.Fatalf("--no-download must not be passed for local .deb: %v", args)
	}
	for _, want := range []string{
		"Dir::Etc::sourcelist=/var/tmp/reddesk-1/sources.list",
		"Dir::Etc::sourceparts=/var/tmp/reddesk-1/sources.list.d",
		"Dir::State::lists=/var/tmp/reddesk-1/lists",
		"Dpkg::Use-Pty=0",
		"--only-upgrade",
		"--no-remove",
		"--no-install-recommends",
		"--assume-yes",
		"install",
		"/var/tmp/reddesk-1/reddesk.deb",
	} {
		if !slices.Contains(args, want) {
			t.Fatalf("missing %q in %v", want, args)
		}
	}
}

func TestPrepareOfflineAptSimulate(t *testing.T) {
	if _, err := os.Stat("/usr/bin/apt-get"); err != nil {
		t.Skip("apt-get unavailable")
	}
	if _, err := os.Stat("/usr/bin/dpkg-deb"); err != nil {
		t.Skip("dpkg-deb unavailable")
	}
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	if err := os.MkdirAll(filepath.Join(root, "DEBIAN"), 0755); err != nil {
		t.Fatal(err)
	}
	control := "Package: reddesk-sim-test\nVersion: 1.0.0\nArchitecture: amd64\nDescription: fixture\nMaintainer: Test <test@example.invalid>\n"
	if err := os.WriteFile(filepath.Join(root, "DEBIAN/control"), []byte(control), 0644); err != nil {
		t.Fatal(err)
	}
	debPath := filepath.Join(dir, "fixture.deb")
	if out, err := exec.Command("/usr/bin/dpkg-deb", "--build", root, debPath).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	sourcesList, sourcesDir, listsDir, err := prepareOfflineApt(dir)
	if err != nil {
		t.Fatal(err)
	}
	args := append([]string{"--simulate"}, aptArgs(debPath, sourcesList, sourcesDir, listsDir)...)
	out, err := exec.Command("/usr/bin/apt-get", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("apt-get --simulate failed: %v\n%s", err, out)
	}
}
