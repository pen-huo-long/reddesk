//go:build linux

package updater

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Install delegates system packages to APT and replaces portable binaries in place.
// The caller exits when the replacement has rendered its first page.
func (r Release) Install(binary []byte) error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	if r.deb != (path == systemPath) {
		return errors.New("安装位置已变化，请重启后再试")
	}
	if r.deb {
		return installDeb(r.Tag, binary)
	}
	self, err := os.Stat("/proc/self/exe")
	if err != nil {
		return err
	}
	return replace(path, self, binary, start)
}

func replace(path string, self os.FileInfo, binary []byte, launch func(string) error) error {
	dir := filepath.Dir(path)
	stage, err := os.MkdirTemp(dir, ".reddesk-update-")
	if err != nil {
		return errors.New("无法写入安装目录，请手动下载")
	}
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(stage)
		}
	}()
	next, old := filepath.Join(stage, "next"), filepath.Join(stage, "previous")
	f, err := os.OpenFile(next, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(binary)
	if err == nil {
		err = f.Chmod(self.Mode().Perm() & 0755)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	// A hard link keeps the old inode alive across the atomic replacement.
	if err = os.Link(path, old); err != nil {
		return err
	}
	info, err := os.Lstat(old)
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(info, self) {
		return errors.New("程序已被替换，请重启后再试")
	}
	if err = os.Rename(next, path); err != nil {
		return err
	}
	if err = launch(path); err != nil {
		if restore := os.Rename(old, path); restore != nil {
			cleanup = false
			return fmt.Errorf("自动恢复失败，旧版保存在 %s", old)
		}
		return fmt.Errorf("新版启动失败，已恢复旧版：%w", err)
	}
	return nil
}

func start(path string) error {
	read, write, err := os.Pipe()
	if err != nil {
		return err
	}
	defer read.Close()
	cmd := exec.Command(path)
	cmd.ExtraFiles = []*os.File{write}
	cmd.Env = append(os.Environ(), "REDDESK_READY_FD=3")
	err = cmd.Start()
	write.Close()
	if err != nil {
		return err
	}
	var ok [1]byte
	err = read.SetReadDeadline(time.Now().Add(20 * time.Second))
	if err == nil {
		_, err = io.ReadFull(read, ok[:])
	}
	if err != nil || ok[0] != 1 {
		cmd.Process.Kill()
		cmd.Wait()
		return errors.New("未收到窗口就绪信号")
	}
	cmd.Process.Release()
	return nil
}

// Ready acknowledges startup to an updating parent through its private pipe.
func Ready() {
	if os.Getenv("REDDESK_READY_FD") != "3" {
		return
	}
	os.Unsetenv("REDDESK_READY_FD")
	pipe := os.NewFile(3, "update-ready")
	if pipe != nil {
		if info, err := pipe.Stat(); err == nil && info.Mode()&os.ModeNamedPipe != 0 {
			pipe.Write([]byte{1})
		}
		pipe.Close()
	}
}
