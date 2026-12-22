// Package updater checks public GitHub releases with no Redmine credentials.
package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const Releases = "https://github.com/pen-huo-long/reddesk/releases"
const latest = "https://api.github.com/repos/pen-huo-long/reddesk/releases/latest"
const maxArchive = 64 << 20
const maxSumsSize = 64 << 10
const sumsFile = "SHA256SUMS"
const sumsSigFile = "SHA256SUMS.sig"

//go:embed release.pub
var publicPEM []byte

var versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

func Newer(tag, current string) bool {
	if !versionPattern.MatchString(tag) || !versionPattern.MatchString(current) {
		return false
	}
	a, b := strings.Split(tag[1:], "."), strings.Split(current[1:], ".")
	for i := range a {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return false
}

type Release struct {
	deb        bool
	goos       string
	legacySum  bool
	Tag        string `json:"tag_name"`
	Notes      string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string
		Size int64
	}
	Size int64 `json:"-"`
}

func (r Release) targetOS() string {
	if r.goos != "" {
		return r.goos
	}
	return runtime.GOOS
}

func (r Release) archive() string {
	if r.deb {
		return "reddesk_" + strings.TrimPrefix(r.Tag, "v") + "_amd64.deb"
	}
	if r.targetOS() == "windows" {
		return "reddesk-" + r.Tag + "-windows-amd64.zip"
	}
	return "reddesk-" + r.Tag + "-linux-amd64.tar.gz"
}

func (r Release) checksum(data []byte) []byte {
	return fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(data), r.archive())
}

func lookupChecksum(sums []byte, name string) (string, bool) {
	found := ""
	for _, raw := range strings.Split(strings.ReplaceAll(string(sums), "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		sumHex := strings.ToLower(fields[0])
		file := strings.TrimPrefix(fields[1], "*")
		if len(sumHex) != sha256.Size*2 {
			continue
		}
		if _, err := hex.DecodeString(sumHex); err != nil {
			continue
		}
		if file == name {
			if found != "" && found != sumHex {
				return "", false
			}
			found = sumHex
		}
	}
	return found, found != ""
}

var client = &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	host := req.URL.Hostname()
	if len(via) > 5 || req.URL.Scheme != "https" || req.URL.User != nil || (host != "github.com" && !strings.HasSuffix(host, ".githubusercontent.com")) {
		return errors.New("拒绝非 GitHub 下载重定向")
	}
	return nil
}}

func get(ctx context.Context, url string, limit int64, progress func(int64)) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "RedDesk-updater")
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("无法连接 GitHub，请检查网络")
	}
	defer res.Body.Close()
	if res.StatusCode == 404 && url == latest {
		return nil, nil
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub 返回 HTTP %d", res.StatusCode)
	}
	if res.ContentLength > limit {
		return nil, errors.New("文件过大")
	}
	var buf bytes.Buffer
	reader := io.LimitReader(res.Body, limit+1)
	for {
		n, err := io.CopyN(&buf, reader, 256<<10)
		if n > 0 && progress != nil {
			progress(int64(buf.Len()))
		}
		if int64(buf.Len()) > limit {
			return nil, errors.New("文件超出大小限制")
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("下载中断")
		}
	}
	return buf.Bytes(), nil
}

func Latest(ctx context.Context, deb bool) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	data, err := get(ctx, latest, 2<<20, nil)
	if err != nil || data == nil {
		return Release{}, err
	}
	return parseRelease(data, deb)
}

func parseRelease(data []byte, deb bool) (Release, error) {
	return parseReleaseWithOS(data, deb, runtime.GOOS)
}

func parseReleaseWithOS(data []byte, deb bool, goos string) (Release, error) {
	r := Release{deb: deb, goos: goos}
	if json.Unmarshal(data, &r) != nil || r.Draft || r.Prerelease || !versionPattern.MatchString(r.Tag) {
		return Release{}, errors.New("无法识别正式版本")
	}
	names := map[string]int64{}
	for _, a := range r.Assets {
		names[a.Name] = a.Size
	}
	name := r.archive()
	r.Size = names[name]
	if r.Size <= 0 || r.Size > maxArchive {
		return Release{}, errors.New("发布包或签名不完整")
	}
	if names[sumsFile] > 0 && names[sumsFile] <= maxSumsSize && names[sumsSigFile] == ed25519.SignatureSize {
		r.legacySum = false
		return r, nil
	}
	if names[name+".sha256"] > 0 && names[name+".sha256.sig"] == ed25519.SignatureSize {
		r.legacySum = true
		return r, nil
	}
	return Release{}, errors.New("发布包或签名不完整")
}

func (r Release) Download(ctx context.Context, current string, progress func(int64)) ([]byte, error) {
	if !Newer(r.Tag, current) || r.Size <= 0 || r.Size > maxArchive {
		return nil, errors.New("版本或文件大小无效")
	}
	name := r.archive()
	baseURL := Releases + "/download/" + r.Tag + "/"
	url := baseURL + name
	if r.legacySum {
		sum, err := get(ctx, url+".sha256", 256, nil)
		if err != nil {
			return nil, err
		}
		sig, err := get(ctx, url+".sha256.sig", ed25519.SignatureSize, nil)
		if err != nil {
			return nil, err
		}
		if err := verifySignature(sum, sig); err != nil {
			return nil, err
		}
		data, err := get(ctx, url, r.Size, progress)
		if err != nil {
			return nil, err
		}
		if int64(len(data)) != r.Size || !bytes.Equal(sum, r.checksum(data)) {
			return nil, errors.New("版本或 SHA-256 校验失败")
		}
		if r.deb {
			return append(sig, data...), nil
		}
		return r.unpack(data)
	}
	sums, err := get(ctx, baseURL+sumsFile, maxSumsSize, nil)
	if err != nil {
		return nil, err
	}
	sig, err := get(ctx, baseURL+sumsSigFile, ed25519.SignatureSize, nil)
	if err != nil {
		return nil, err
	}
	if err := verifySignature(sums, sig); err != nil {
		return nil, err
	}
	wantHex, ok := lookupChecksum(sums, name)
	if !ok {
		return nil, errors.New("校验清单中缺少对应安装包")
	}
	data, err := get(ctx, url, r.Size, progress)
	if err != nil {
		return nil, err
	}
	actual := sha256.Sum256(data)
	if int64(len(data)) != r.Size || hex.EncodeToString(actual[:]) != wantHex {
		return nil, errors.New("版本或 SHA-256 校验失败")
	}
	if r.deb {
		return packDebPayload(sums, sig, data), nil
	}
	return r.unpack(data)
}

func verifySignature(sum, sig []byte) error {
	block, _ := pem.Decode(publicPEM)
	if block == nil {
		return errors.New("缺少发布公钥")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	pub, ok := key.(ed25519.PublicKey)
	if err != nil || !ok || !ed25519.Verify(pub, sum, sig) {
		return errors.New("发布签名无效，已停止更新")
	}
	return nil
}

func (r Release) unpack(data []byte) ([]byte, error) {
	if r.targetOS() != "linux" {
		return nil, errors.New("当前平台请前往发布页手动下载安装包")
	}
	name := r.archive()
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tr := tar.NewReader(io.LimitReader(gz, 160<<20))
	for {
		h, err := tr.Next()
		if err != nil {
			return nil, errors.New("安装包格式错误")
		}
		if h.Name != strings.TrimSuffix(name, ".tar.gz")+"/reddesk" {
			continue
		}
		if h.Typeflag != tar.TypeReg || h.Size <= 0 || h.Size > 128<<20 {
			return nil, errors.New("程序文件无效")
		}
		return io.ReadAll(tr)
	}
}
