package updater

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"
)

func TestDebDownloadAndReverification(t *testing.T) {
	priv := testSigner(t)
	data := []byte("synthetic installer")
	name := "reddesk_1.2.3_amd64.deb"
	sums := []byte(fmt.Sprintf("%s  %s\n", sha256SumHex(data), name))
	meta := fmt.Appendf(nil, `{"tag_name":"v1.2.3","assets":[{"name":"%s","size":%d},{"name":"SHA256SUMS","size":%d},{"name":"SHA256SUMS.sig","size":64}]}`, name, len(data), len(sums))
	if _, err := parseReleaseWithOS(meta, false, "linux"); err == nil {
		t.Fatal("portable client accepted deb-only release")
	}
	r, err := parseReleaseWithOS(meta, true, "linux")
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(priv, sums)
	baseURL := Releases + "/download/v1.2.3/"
	url := baseURL + name
	files := map[string][]byte{url: data, baseURL + sumsFile: sums, baseURL + sumsSigFile: sig}
	client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		b, ok := files[req.URL.String()]
		if !ok {
			t.Fatal("unexpected URL", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
	})
	payload, err := r.Download(t.Context(), "v1.2.2", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadDeb(bytes.NewReader(payload), r.Tag, "v1.2.2")
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("signed package rejected", err)
	}
	for _, tc := range []struct {
		tag, current string
		input        []byte
	}{
		{"v1.2.3", "v1.2.3", payload},
		{"v1.2.3", "v2.0.0", payload},
		{"v1.2.4", "v1.2.2", payload},
		{"v1.2.3", "", payload},
		{"v1.2.3", "v1.2.2", payload[:10]},
		{"v1.2.3", "v1.2.2", payload[:len(payload)-1]},
	} {
		if _, err := ReadDeb(bytes.NewReader(tc.input), tc.tag, tc.current); err == nil {
			t.Fatal("accepted invalid stream or version")
		}
	}
	sig[0] ^= 1
	if _, err = r.Download(t.Context(), "v1.2.2", nil); err == nil {
		t.Fatal("download accepted a bad signature")
	}
	sig[0] ^= 1
	payload[len(payload)-1] ^= 1
	if _, err = ReadDeb(bytes.NewReader(payload), r.Tag, "v1.2.2"); err == nil {
		t.Fatal("helper accepted a corrupted package")
	}
	payload[len(payload)-1] ^= 1
	payload[12] ^= 1
	if _, err = ReadDeb(bytes.NewReader(payload), r.Tag, "v1.2.2"); err == nil {
		t.Fatal("helper accepted a bad signature")
	}
	// 兼容旧版单行签名流
	legacySum := r.checksum(data)
	legacySig := ed25519.Sign(priv, legacySum)
	legacyPayload := append(legacySig, data...)
	if got, err := ReadDeb(bytes.NewReader(legacyPayload), r.Tag, "v1.2.2"); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("legacy signed package rejected: %v", err)
	}
}

func sha256SumHex(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func TestDebRestartRequiresSuccessfulUpgrade(t *testing.T) {
	const tag = "v1.2.3"
	version := func() string { return tag }
	count := 0
	launch := func(path string) error {
		count++
		if path != "/usr/bin/reddesk" {
			t.Fatal(path)
		}
		return nil
	}
	for _, tc := range []struct{ code, want string }{{"126", "取消"}, {"127", "未授权"}, {"2", "复验失败"}, {"1", "安装失败"}} {
		err := exec.Command("/bin/sh", "-c", "exit "+tc.code).Run()
		if err = finishDeb(tag, err, version, launch); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatal(tc.code, err)
		}
	}
	if err := finishDeb(tag, nil, func() string { return "v1.2.2" }, launch); err == nil || count != 0 {
		t.Fatal("restarted despite failure")
	}
	if err := finishDeb(tag, nil, version, launch); err != nil || count != 1 {
		t.Fatal("did not restart", err)
	}
	if err := finishDeb(tag, nil, version, func(string) error { return errors.New("no window") }); err == nil || !strings.Contains(err.Error(), "已安装") {
		t.Fatal(err)
	}
}

func TestDebErrorDetail(t *testing.T) {
	err := exec.Command("/bin/sh", "-c", "exit 1").Run()
	got := finishDebWithDetail("v1.2.3", err, "W: some warning\nE: Could not get lock /var/lib/dpkg/lock-frontend\n", func() string { return "v1.2.2" }, nil)
	if got == nil || !strings.Contains(got.Error(), "系统安装失败") || !strings.Contains(got.Error(), "E: Could not get lock /var/lib/dpkg/lock-frontend") {
		t.Fatalf("unexpected error: %v", got)
	}
	long := strings.Repeat("字", 80)
	summary := summarizeAptError("E: " + long)
	if !strings.HasSuffix(summary, "…") || len(summary) > 164 {
		t.Fatalf("unexpected truncated summary (len=%d): %q", len(summary), summary)
	}
}
