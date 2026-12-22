package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	for _, tag := range []string{"v1.9.0", "v1.8.99", "v2.0", "v2.0.0-alpha", "v02.0.0", "../../v2.0.0", "snapshot"} {
		if Newer(tag, "v1.9.0") {
			t.Fatal(tag)
		}
	}
	if !Newer("v1.10.0", "v1.9.0") || Newer("v1.10.0", "snapshot") {
		t.Fatal("invalid ordering")
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testSigner(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	oldKey, oldTransport := publicPEM, client.Transport
	t.Cleanup(func() { publicPEM = oldKey; client.Transport = oldTransport })
	publicPEM = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	return priv
}

func TestSignedUpdate(t *testing.T) {
	priv := testSigner(t)
	name := "reddesk-v1.2.3-linux-amd64"
	var data bytes.Buffer
	gz := gzip.NewWriter(&data)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name + "/reddesk", Size: 3, Mode: 0755}); err != nil {
		t.Fatal(err)
	}
	tw.Write([]byte("new"))
	tw.Close()
	gz.Close()
	archive := name + ".tar.gz"
	sums := []byte(fmt.Sprintf("%x  %s\n%x  reddesk-v1.2.3-windows-amd64.zip\n",
		sha256.Sum256(data.Bytes()), archive, sha256.Sum256([]byte("winzip"))))
	sig := ed25519.Sign(priv, sums)
	baseURL := Releases + "/download/v1.2.3/"
	url := baseURL + archive
	files := map[string][]byte{
		latest: fmt.Appendf(nil,
			`{"tag_name":"v1.2.3","assets":[{"name":"%s","size":%d},{"name":"reddesk-v1.2.3-windows-amd64.zip","size":6},{"name":"SHA256SUMS","size":%d},{"name":"SHA256SUMS.sig","size":64}]}`,
			archive, data.Len(), len(sums)),
		url:                   data.Bytes(),
		baseURL + sumsFile:    sums,
		baseURL + sumsSigFile: sig,
	}
	client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		b, ok := files[req.URL.String()]
		if !ok || req.Header.Get("Authorization") != "" || req.Header.Get("X-Redmine-API-Key") != "" {
			t.Fatal("unexpected request", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
	})
	r, err := parseReleaseWithOS(files[latest], false, "linux")
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Download(t.Context(), "v1.0.0", nil)
	if err != nil || string(got) != "new" {
		t.Fatal(err)
	}
	if wr, err := parseReleaseWithOS(files[latest], false, "windows"); err != nil || wr.archive() != "reddesk-v1.2.3-windows-amd64.zip" {
		t.Fatalf("unexpected windows release parse: err=%v archive=%s", err, wr.archive())
	}
	for _, key := range []string{baseURL + sumsSigFile, baseURL + sumsFile, url} {
		files[key][0] ^= 1
		if _, err = r.Download(t.Context(), "v1.0.0", nil); err == nil {
			t.Fatalf("accepted corruption: %s", key)
		}
		files[key][0] ^= 1
	}
	if _, err = r.Download(t.Context(), "v1.2.4", nil); err == nil {
		t.Fatal("downgrade")
	}
	if _, err = parseReleaseWithOS([]byte(strings.Replace(string(files[latest]), "{", `{"draft":true,`, 1)), false, "linux"); err == nil {
		t.Fatal("draft")
	}
	// 兼容旧版单包 .sha256 / .sha256.sig 格式
	legacyHash := []byte(fmt.Sprintf("%x  %s\n", sha256.Sum256(data.Bytes()), archive))
	legacyMeta := fmt.Appendf(nil, `{"tag_name":"v1.2.3","assets":[{"name":"%[1]s","size":%[2]d},{"name":"%[1]s.sha256","size":%[3]d},{"name":"%[1]s.sha256.sig","size":64}]}`, archive, data.Len(), len(legacyHash))
	files[url+".sha256"] = legacyHash
	files[url+".sha256.sig"] = ed25519.Sign(priv, legacyHash)
	lr, err := parseReleaseWithOS(legacyMeta, false, "linux")
	if err != nil {
		t.Fatal("legacy parse failed:", err)
	}
	if got, err = lr.Download(t.Context(), "v1.0.0", nil); err != nil || string(got) != "new" {
		t.Fatal("legacy download failed:", err)
	}
}

func TestRollbackAndRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "reddesk")
	if err := os.WriteFile(path, []byte("old"), 0755); err != nil {
		t.Fatal(err)
	}
	self, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"invalid executable", "#!/bin/sh\nexit 1\n"} {
		if err := replace(path, self, []byte(bad), start); err == nil {
			t.Fatal("failed to detect launch error")
		}
		if got, _ := os.ReadFile(path); string(got) != "old" {
			t.Fatal("rollback failed")
		}
	}
	script := "#!/bin/sh\nprintf '\\001' >&3\n"
	if err := replace(path, self, []byte(script), start); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != script {
		t.Fatal("replacement failed")
	}
	if err := replace(path, self, []byte("bad"), start); err == nil {
		t.Fatal("stale process replaced newer binary")
	}
}

func TestSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := Settings{Manual: true, AutoDownload: true, Skip: "v1.2.3"}
	if err := s.Save(); err != nil || Load() != s {
		t.Fatal(err)
	}
}
