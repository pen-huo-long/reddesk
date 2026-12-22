package updater

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"unicode/utf8"
)

const systemPath = "/usr/bin/reddesk"
const helperPath = "/usr/lib/reddesk/reddesk-update"
const maxHelperErr = 4096

var debStreamMagic = []byte("REDDESK2")

type limitedBuffer struct {
	buf bytes.Buffer
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if rem := maxHelperErr - b.buf.Len(); rem > 0 {
		b.buf.Write(p[:min(len(p), rem)])
	}
	return len(p), nil
}

func finishDeb(tag string, err error, installed func() string, launch func(string) error) error {
	return finishDebWithDetail(tag, err, "", installed, launch)
}

func summarizeAptError(raw string) string {
	var lastErr, lastNonEmpty string
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lastNonEmpty = line
		if strings.HasPrefix(line, "E:") {
			lastErr = line
		}
	}
	msg := lastErr
	if msg == "" {
		msg = lastNonEmpty
	}
	if len(msg) > 160 {
		msg = msg[:160]
		for len(msg) > 0 && !utf8.ValidString(msg) {
			msg = msg[:len(msg)-1]
		}
		msg += "…"
	}
	return msg
}

func finishDebWithDetail(tag string, err error, stderr string, installed func() string, launch func(string) error) error {
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			switch exit.ExitCode() {
			case 126:
				return errors.New("已取消系统授权，未安装更新")
			case 127:
				return errors.New("系统未授权，请检查桌面授权服务")
			case 2:
				return errors.New("安装包复验失败或系统版本已变化，请重新检查更新")
			}
			if detail := summarizeAptError(stderr); detail != "" {
				return fmt.Errorf("系统安装失败：%s（可关闭其他包管理器后重试或手动安装）", detail)
			}
			return errors.New("系统安装失败，请关闭其他包管理器后重试或手动安装")
		}
		return errors.New("无法启动系统授权，请安装 pkexec 或手动安装 .deb")
	}
	if installed() != tag {
		return errors.New("未确认新版安装完成，请检查系统包管理器")
	}
	if err := launch(systemPath); err != nil {
		return errors.New("新版已安装，请从系统菜单重新启动 RedDesk")
	}
	return nil
}

func packDebPayload(sums, sig, data []byte) []byte {
	var header [12]byte
	copy(header[:8], debStreamMagic)
	binary.BigEndian.PutUint32(header[8:12], uint32(len(sums)))
	out := make([]byte, 0, len(header)+ed25519.SignatureSize+len(sums)+len(data))
	out = append(out, header[:]...)
	out = append(out, sig...)
	out = append(out, sums...)
	out = append(out, data...)
	return out
}

// ReadDeb verifies the stream again after authorization. No user-selected path,
// package name or package manager options cross the privilege boundary.
func ReadDeb(in io.Reader, tag, current string) ([]byte, error) {
	if !Newer(tag, current) {
		return nil, errors.New("not a newer RedDesk version")
	}
	head := make([]byte, ed25519.SignatureSize)
	if _, err := io.ReadFull(in, head); err != nil {
		return nil, err
	}
	r := Release{Tag: tag, deb: true}
	if bytes.Equal(head[:8], debStreamMagic) {
		sumsLen := binary.BigEndian.Uint32(head[8:12])
		if sumsLen == 0 || sumsLen > maxSumsSize {
			return nil, errors.New("invalid checksum manifest size")
		}
		rem := make([]byte, 12+int(sumsLen))
		if _, err := io.ReadFull(in, rem); err != nil {
			return nil, err
		}
		sig := make([]byte, ed25519.SignatureSize)
		copy(sig[:52], head[12:])
		copy(sig[52:], rem[:12])
		sums := rem[12:]
		if err := verifySignature(sums, sig); err != nil {
			return nil, err
		}
		wantHex, ok := lookupChecksum(sums, r.archive())
		if !ok {
			return nil, errors.New("checksum entry missing")
		}
		data, err := io.ReadAll(io.LimitReader(in, maxArchive+1))
		if err != nil || len(data) == 0 || len(data) > maxArchive {
			return nil, errors.New("invalid package size")
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != wantHex {
			return nil, errors.New("checksum mismatch")
		}
		return data, nil
	}
	// Legacy stream format: 64-byte signature over single-line checksum + package bytes.
	data, err := io.ReadAll(io.LimitReader(in, maxArchive+1))
	if err != nil || len(data) == 0 || len(data) > maxArchive {
		return nil, errors.New("invalid package size")
	}
	if err := verifySignature(r.checksum(data), head); err != nil {
		return nil, err
	}
	return data, nil
}
