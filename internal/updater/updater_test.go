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
	hash := []byte(fmt.Sprintf("%x  %s\n", sha256.Sum256(data.Bytes()), archive))
	url := Releases + "/download/v1.2.3/" + archive
	files := map[string][]byte{
		latest: fmt.Appendf(nil, `{"tag_name":"v1.2.3","assets":[{"name":"%[1]s","size":%[2]d},{"name":"%[1]s.sha256","size":100},{"name":"%[1]s.sha256.sig","size":64}]}`, archive, data.Len()),
		url:    data.Bytes(), url + ".sha256": hash, url + ".sha256.sig": ed25519.Sign(priv, hash),
	}
	client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		b, ok := files[req.URL.String()]
		if !ok || req.Header.Get("Authorization") != "" || req.Header.Get("X-Redmine-API-Key") != "" {
			t.Fatal("unexpected request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
	})
	r, err := Latest(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Download(t.Context(), "v1.0.0", nil)
	if err != nil || string(got) != "new" {
		t.Fatal(err)
	}
	for _, suffix := range []string{".sha256.sig", ".sha256", ""} {
		files[url+suffix][0] ^= 1
		if _, err = r.Download(t.Context(), "v1.0.0", nil); err == nil {
			t.Fatalf("accepted corruption: %s", suffix)
		}
		files[url+suffix][0] ^= 1
	}
	if _, err = r.Download(t.Context(), "v1.2.4", nil); err == nil {
		t.Fatal("downgrade")
	}
	if _, err = parseRelease([]byte(strings.Replace(string(files[latest]), "{", `{"draft":true,`, 1)), false); err == nil {
		t.Fatal("draft")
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
